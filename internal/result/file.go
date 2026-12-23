package result

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

// The one format of the files this package reads.
const format = 1

// ReadReplay reads a replay output, as strictly as ReadStrict does.
func ReadReplay(r io.Reader) (Replay, error) {
	var replay Replay
	err := ReadStrict(r, &replay)
	if err == nil && replay.Format != format {
		err = fmt.Errorf("format %d, want %d", replay.Format, format)
	}
	// agreement may be left out, so ReadStrict does not ask for it.
	if err == nil && replay.RanLive != (replay.Agreement != nil) {
		err = fmt.Errorf("ran_live is %t, but agreement is there only if the set ran live", replay.RanLive)
	}
	if err != nil {
		return Replay{}, fmt.Errorf("read replay output: %w", err)
	}
	return replay, nil
}

// ReadScore reads a score, as strictly as ReadStrict does.
func ReadScore(r io.Reader) (Score, error) {
	var score Score
	err := ReadStrict(r, &score)
	if err == nil && score.Format != format {
		err = fmt.Errorf("format %d, want %d", score.Format, format)
	}
	if err != nil {
		return Score{}, fmt.Errorf("read score: %w", err)
	}
	return score, nil
}

// WriteJSON writes v indented, for people to read too: <, > and & stay as they
// are. If v cannot be written as JSON, nothing is written.
func WriteJSON(w io.Writer, v any) error {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(v); err != nil {
		return fmt.Errorf("write %T as JSON: %w", v, err)
	}
	return nil
}

// Marshal is json.Marshal, but leaves <, > and & as they are: alert expressions
// are full of them. Every MarshalJSON of our files uses it, because what one of
// them has escaped stays escaped.
func Marshal(v any) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(v)
	return out.Bytes(), err
}

// Time is a time as our files have it: UTC, with three digits of a second. A
// type that holds times writes them through this one.
type Time time.Time

// MarshalJSON cuts off what is finer than a millisecond.
func (t Time) MarshalJSON() ([]byte, error) {
	utc := time.Time(t).UTC()
	if year := utc.Year(); year < 0 || year > 9999 {
		return nil, fmt.Errorf("write the time %v: the year does not fit in four digits", utc)
	}
	return []byte(utc.Format(`"2006-01-02T15:04:05.000Z"`)), nil
}
