package recording

import (
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// Recording is everything a judge needs from an unpacked recording. Holding it
// in one value keeps the judges free of files.
type Recording struct {
	Dir            string
	Manifest       Manifest
	ManifestSHA256 string       // of the bytes of manifest.json
	Faults         []spec.Fault // from faults/, sorted by id: every check that was meant to run
	LastSample     time.Time    // of the metrics in tsdb/
}
