package recording

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A block of the metrics as far as Open reads it.
const (
	olderBlock = "tsdb/01A/meta.json"
	newerBlock = "tsdb/01B/meta.json" // neither the first listed nor the last
	oldBlock   = "tsdb/01C/meta.json"
)

// files are the files of a small made-up recording, without its manifest.
func files() map[string]string {
	return map[string]string{
		"faults/quiet.yaml": "format: 1\nid: quiet\nname: nothing\nbreaks: nothing\n",
		"rules.json":        "made-up rules\n",
		olderBlock:          `{"maxTime": 981194400000}`,
		newerBlock:          `{"maxTime": 981199800500}`,
		oldBlock:            `{"maxTime": 981190800000}`,
		"tsdb/01B/index":    "made-up index\n",
	}
}

func put(t testing.TB, dir, name, text string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// recorded makes a folder with these files and a manifest that lists them.
func recorded(t testing.TB, content map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range content {
		put(t, dir, name, text)
	}
	list(t, dir, func(*Manifest) {})
	return dir
}

// list writes the manifest of dir, after change has had its way with it.
func list(t testing.TB, dir string, change func(*Manifest)) {
	t.Helper()
	found, err := Files(dir)
	if err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{ID: "made-up", Checks: []CheckRun{}, PrometheusFailures: []Failure{}, Files: found}
	change(&manifest)
	put(t, dir, "manifest.json", written(t, manifest))
}

func TestFilesGivesSizeAndChecksumSortedByPath(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "a/b", "abc")
	put(t, dir, "a.txt", "")
	got, err := Files(dir)
	if err != nil {
		t.Fatal(err)
	}
	// The checksums are the published SHA-256 of "" and of "abc".
	want := []File{
		{"a.txt", 0, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{"a/b", 3, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("Files gives %v, want %v", got, want)
	}
}

func TestOpen(t *testing.T) {
	dir := recorded(t, files())
	got, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Dir != dir || got.Manifest.ID != "made-up" || len(got.Manifest.Files) != 6 {
		t.Errorf("folder %q, manifest %+v", got.Dir, got.Manifest)
	}
	text, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if want := sha256.Sum256(text); got.ManifestSHA256 != hex.EncodeToString(want[:]) {
		t.Errorf("manifest checksum %s", got.ManifestSHA256)
	}
	if len(got.Faults) != 1 || got.Faults[0].ID != "quiet" {
		t.Errorf("faults %+v, want the quiet one", got.Faults)
	}
	// One millisecond before the end of the newer block.
	if want := time.Date(2001, 2, 3, 11, 30, 0, 499e6, time.UTC); !got.LastSample.Equal(want) {
		t.Errorf("last sample %v, want %v", got.LastSample.UTC(), want)
	}
}

// Whether a run without a fault file may be scored is not for Open to say.
func TestOpenTakesARecordingWithoutFaultFiles(t *testing.T) {
	content := files()
	delete(content, "faults/quiet.yaml")
	got, err := Open(recorded(t, content))
	if err != nil || len(got.Faults) != 0 {
		t.Errorf("faults %+v, error %v, want none of both", got.Faults, err)
	}
}

func TestOpenRefusesAFolderThatIsNotAsListed(t *testing.T) {
	tests := []struct {
		want   string
		change func(dir string)
	}{
		{"rules.json has sha256", func(dir string) { put(t, dir, "rules.json", "made-up RULES\n") }},
		{"rules.json has 3 bytes", func(dir string) { put(t, dir, "rules.json", "abc") }},
		{"listed but not there: rules.json", func(dir string) { os.Remove(filepath.Join(dir, "rules.json")) }},
		{"extra.json is not listed", func(dir string) { put(t, dir, "extra.json", "") }},
		{"tsdb/01B/extra is not listed", func(dir string) { put(t, dir, "tsdb/01B/extra", "") }},
		// Only the manifest at the top is let off, and a hidden file is a file.
		{"tsdb/01B/manifest.json is not listed", func(dir string) { put(t, dir, "tsdb/01B/manifest.json", "") }},
		{".hidden is not listed", func(dir string) { put(t, dir, ".hidden", "") }},
		{"link is not a regular file", func(dir string) { os.Symlink("rules.json", filepath.Join(dir, "link")) }},
		{"is listed twice", func(dir string) {
			list(t, dir, func(m *Manifest) { m.Files = append(m.Files, m.Files[0]) })
		}},
		{"read manifest", func(dir string) { put(t, dir, "manifest.json", "{}") }},
		{"manifest.json", func(dir string) { os.Remove(filepath.Join(dir, "manifest.json")) }},
	}
	for _, test := range tests {
		dir := recorded(t, files())
		test.change(dir)
		_, err := Open(dir)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("error %v, want one with %q", err, test.want)
		}
	}
}

// These folders are as listed. What is in them cannot be read.
func TestOpenRefusesContentItCannotRead(t *testing.T) {
	tests := []struct{ name, text, want string }{
		{"faults/quiet.yaml", "surprise: 1\n", "fault file"},
		{newerBlock, "not JSON", "01B/meta.json: invalid character"},
		{newerBlock, `{"minTime": 1}`, "01B/meta.json: no maxTime"},
	}
	for _, test := range tests {
		content := files()
		content[test.name] = test.text
		_, err := Open(recorded(t, content))
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("error %v, want one with %q", err, test.want)
		}
	}
	content := files()
	delete(content, olderBlock)
	delete(content, newerBlock)
	delete(content, oldBlock)
	if _, err := Open(recorded(t, content)); err == nil || !strings.Contains(err.Error(), "no block in tsdb/") {
		t.Errorf("no blocks: error %v", err)
	}
}

// Whatever a block says about itself, reading it must not panic, and a time that
// is accepted is not before 1970.
func FuzzLastSample(f *testing.F) {
	f.Add(`{"maxTime": 981199800500}`)
	f.Fuzz(func(t *testing.T, text string) {
		dir := t.TempDir()
		put(t, dir, newerBlock, text)
		last, err := lastSample(dir, []File{{Path: newerBlock}})
		if err == nil && last.Before(time.UnixMilli(0)) {
			t.Fatalf("%q gives %v", text, last)
		}
	})
}
