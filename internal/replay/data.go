package replay

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/prometheus/prometheus/model/labels"
	"github.com/prometheus/prometheus/storage"
	"github.com/prometheus/prometheus/tsdb"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
)

// data is the blocks of a recording, without what the live rules wrote.
type data struct {
	db       *tsdb.DBReadOnly
	blocks   []tsdb.BlockReader
	hidden   map[string]bool // metric names
	from, to time.Time       // first and last sample
}

// openData opens the blocks in dir for reading only. Temporary files go into
// scratch, so that nothing is written to the recording.
func openData(dir, scratch string, live recording.Rules) (*data, error) {
	if len(live.Groups) == 0 {
		return nil, errors.New("no live rules, so what they wrote cannot be hidden")
	}
	d, err := openBlocks(dir, scratch)
	if err != nil {
		return nil, err
	}
	d.hidden = map[string]bool{"ALERTS": true, "ALERTS_FOR_STATE": true}
	for _, group := range live.Groups {
		for _, rule := range group.Rules {
			if rule.Kind == "recording" {
				d.hidden[rule.Name] = true
			}
		}
	}
	return d, nil
}

// openAsRecorded opens the blocks in dir with nothing hidden, for what is read
// about the run itself. done closes them and deletes what opening them needed.
func openAsRecorded(dir string) (d *data, done func(), err error) {
	scratch, err := os.MkdirTemp("", "noticed-read-*")
	if err != nil {
		return nil, nil, err
	}
	d, err = openBlocks(dir, scratch)
	if err != nil {
		os.RemoveAll(scratch)
		return nil, nil, err
	}
	return d, func() { d.close(); os.RemoveAll(scratch) }, nil
}

// openBlocks opens the blocks in dir, with nothing hidden yet.
func openBlocks(dir, scratch string) (*data, error) {
	d := &data{}
	var err error
	d.db, err = tsdb.OpenDBReadOnly(dir, scratch, noLog)
	if err != nil {
		return nil, err
	}
	d.blocks, err = d.db.Blocks()
	if err == nil && len(d.blocks) == 0 {
		err = errors.New("no blocks")
	}
	if err != nil {
		d.close()
		return nil, fmt.Errorf("open the data in %s: %w", dir, err)
	}
	first, end := d.blocks[0].Meta().MinTime, d.blocks[0].Meta().MaxTime
	for _, block := range d.blocks {
		first, end = min(first, block.Meta().MinTime), max(end, block.Meta().MaxTime)
	}
	// The end of a block is one millisecond after its last sample.
	d.from, d.to = time.UnixMilli(first).UTC(), time.UnixMilli(end-1).UTC()
	return d, nil
}

func (d *data) close() { _ = d.db.Close() }

// with gives the recording, without what is hidden, together with more: the
// replay adds what it writes itself, the series of the set's recording rules and
// its ALERTS.
func (d *data) with(more ...storage.Queryable) storage.Queryable {
	return storage.QueryableFunc(func(mint, maxt int64) (storage.Querier, error) {
		var all []storage.Querier
		for _, block := range d.blocks {
			q, err := tsdb.NewBlockQuerier(block, mint, maxt)
			if err != nil {
				return nil, errors.Join(err, closeAll(all))
			}
			all = append(all, hiding{q, d.hidden})
		}
		for _, other := range more {
			q, err := other.Querier(mint, maxt)
			if err != nil {
				return nil, errors.Join(err, closeAll(all))
			}
			all = append(all, q)
		}
		// All of them are primary: an error of a secondary one is only a warning.
		return storage.NewMergeQuerier(all, nil, storage.ChainedSeriesMerge), nil
	})
}

func closeAll(queriers []storage.Querier) error {
	var errs []error
	for _, q := range queriers {
		errs = append(errs, q.Close())
	}
	return errors.Join(errs...)
}

// hiding is a querier that does not give the series with a hidden name.
type hiding struct {
	storage.Querier
	hidden map[string]bool
}

func (h hiding) Select(ctx context.Context, sorted bool, hints *storage.SelectHints, matchers ...*labels.Matcher) storage.SeriesSet {
	return hidingSet{h.Querier.Select(ctx, sorted, hints, matchers...), h.hidden}
}

type hidingSet struct {
	storage.SeriesSet
	hidden map[string]bool
}

func (s hidingSet) Next() bool {
	for s.SeriesSet.Next() {
		if !s.hidden[s.At().Labels().Get(labels.MetricName)] {
			return true
		}
	}
	return false
}

// openOwn makes an empty database for what the replay writes.
func openOwn(dir string) (*tsdb.DB, error) {
	options := tsdb.DefaultOptions()
	options.WALSegmentSize = -1 // no log: it is deleted after the replay
	// Blocks so long that the data is never cut into them while it is written.
	options.MinBlockDuration = (1000 * time.Hour).Milliseconds()
	options.MaxBlockDuration = options.MinBlockDuration
	options.RetentionDuration = 0
	return tsdb.Open(dir, noLog, nil, options, nil)
}

// MetricNames lists the names of the metrics in the data in dir, sorted, without
// what the live rules wrote.
func MetricNames(ctx context.Context, dir string, live recording.Rules) ([]string, error) {
	scratch, err := os.MkdirTemp("", "noticed-names-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	d, err := openData(dir, scratch, live)
	if err != nil {
		return nil, err
	}
	defer d.close()
	var names []string
	for _, block := range d.blocks {
		q, err := tsdb.NewBlockQuerier(block, d.from.UnixMilli(), d.to.UnixMilli())
		if err != nil {
			return nil, err
		}
		found, _, err := q.LabelValues(ctx, labels.MetricName, nil)
		// The names are copied, because they point into the block that is closed later.
		for _, name := range found {
			names = append(names, strings.Clone(name))
		}
		if err := errors.Join(err, q.Close()); err != nil {
			return nil, fmt.Errorf("list the metric names in %s: %w", dir, err)
		}
	}
	slices.Sort(names)
	return slices.DeleteFunc(slices.Compact(names), func(name string) bool { return d.hidden[name] }), nil
}
