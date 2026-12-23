package recording

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/spec"
)

// The one file that the manifest does not list: it cannot hold its own checksum.
const manifestName = "manifest.json"

// Open reads an unpacked recording. It refuses a folder that does not hold
// exactly the files that its manifest lists. It does not say whether the run may
// be scored.
func Open(dir string) (Recording, error) {
	recording, err := open(dir)
	if err != nil {
		return Recording{}, fmt.Errorf("open the recording in %s: %w", dir, err)
	}
	return recording, nil
}

func open(dir string) (Recording, error) {
	text, err := os.ReadFile(filepath.Join(dir, manifestName))
	if err != nil {
		return Recording{}, err
	}
	manifest, err := ReadManifest(bytes.NewReader(text))
	if err != nil {
		return Recording{}, err
	}
	if err := checkFiles(dir, manifest.Files); err != nil {
		return Recording{}, err
	}
	// Packing drops an empty folder, so there may be no faults/ at all. That a
	// run lacks its fault files is for its judge to say.
	faults, err := spec.ReadFaults(filepath.Join(dir, "faults"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Recording{}, err
	}
	last, err := lastSample(dir, manifest.Files)
	if err != nil {
		return Recording{}, err
	}
	sum := sha256.Sum256(text)
	return Recording{
		Dir: dir, Manifest: manifest, ManifestSHA256: hex.EncodeToString(sum[:]),
		Faults: faults, LastSample: last,
	}, nil
}

// checkFiles compares the folder with the list in its manifest.
func checkFiles(dir string, listed []File) error {
	found, err := Files(dir)
	if err != nil {
		return err
	}
	missing := map[string]File{} // listed, and not seen in the folder yet
	for _, file := range listed {
		if _, twice := missing[file.Path]; twice {
			return fmt.Errorf("%s is listed twice", file.Path)
		}
		missing[file.Path] = file
	}
	for _, file := range found {
		if file.Path == manifestName {
			continue
		}
		want, ok := missing[file.Path]
		switch {
		case !ok:
			return fmt.Errorf("%s is not listed in the manifest", file.Path)
		case file.Bytes != want.Bytes:
			return fmt.Errorf("%s has %d bytes, the manifest says %d", file.Path, file.Bytes, want.Bytes)
		case file.SHA256 != want.SHA256:
			return fmt.Errorf("%s has sha256 %s, the manifest says %s", file.Path, file.SHA256, want.SHA256)
		}
		delete(missing, file.Path)
	}
	if len(missing) > 0 {
		names := strings.Join(slices.Sorted(maps.Keys(missing)), ", ")
		return fmt.Errorf("listed but not there: %s", names)
	}
	return nil
}

// lastSample is the time of the last sample in the blocks of tsdb/, taken from
// where they say they end, in meta.json. A snapshot writes the newest samples as
// a block of their own, which ends one millisecond after its last sample. Older
// blocks end before that, at a round time. So the largest end counts.
func lastSample(dir string, files []File) (time.Time, error) {
	var end int64
	for _, file := range files {
		if isMeta, _ := path.Match("tsdb/*/meta.json", file.Path); !isMeta {
			continue
		}
		text, err := os.ReadFile(filepath.Join(dir, file.Path))
		if err != nil {
			return time.Time{}, err
		}
		var meta struct {
			MaxTime int64 `json:"maxTime"` // milliseconds since 1970
		}
		if err := json.Unmarshal(text, &meta); err != nil {
			return time.Time{}, fmt.Errorf("read %s: %w", file.Path, err)
		}
		if meta.MaxTime <= 0 {
			return time.Time{}, fmt.Errorf("read %s: no maxTime", file.Path)
		}
		end = max(end, meta.MaxTime)
	}
	if end == 0 {
		return time.Time{}, errors.New("no block in tsdb/: the recording has no metrics")
	}
	return time.UnixMilli(end - 1).UTC(), nil
}
