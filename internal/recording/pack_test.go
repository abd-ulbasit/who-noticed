package recording

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// packed packs dir into a new file and gives its name and checksum.
func packed(t testing.TB, dir string) (archive, sum string) {
	t.Helper()
	archive = filepath.Join(t.TempDir(), "made-up.tar.gz")
	sum, err := Pack(dir, archive)
	if err != nil {
		t.Fatal(err)
	}
	return archive, sum
}

func read(t testing.TB, path string) []byte {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestAPackedRecordingUnpacksAndOpens(t *testing.T) {
	dir := recorded(t, files())
	archive, sum := packed(t, dir)
	out := filepath.Join(t.TempDir(), "not-there-yet", "made-up")
	if err := Unpack(archive, sum, out); err != nil {
		t.Fatal(err)
	}
	before, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	after, err := Open(out)
	if err != nil || after.ManifestSHA256 != before.ManifestSHA256 {
		t.Errorf("unpacked: %v, manifest checksum %s, want %s", err, after.ManifestSHA256, before.ManifestSHA256)
	}
}

// The folder is the same, but its times and permissions are not.
func TestPackGivesTheSameBytesForTheSameFiles(t *testing.T) {
	dir := recorded(t, files())
	first, firstSum := packed(t, dir)
	old := time.Date(2001, 2, 3, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(dir, "rules.json"), old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "rules.json"), 0o600); err != nil {
		t.Fatal(err)
	}
	second, secondSum := packed(t, dir)
	if firstSum != secondSum || !bytes.Equal(read(t, first), read(t, second)) {
		t.Errorf("two archives of the same files differ: %s and %s", firstSum, secondSum)
	}
	if _, onDisk, err := sumFile(first); err != nil || onDisk != firstSum {
		t.Errorf("Pack says %s, the archive has %s (%v)", firstSum, onDisk, err)
	}
}

func TestPackSortsNamesAndLeavesOutTimesAndOwners(t *testing.T) {
	archive, _ := packed(t, recorded(t, files()))
	zipped, err := gzip.NewReader(bytes.NewReader(read(t, archive)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for in := tar.NewReader(zipped); ; {
		header, err := in.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, header.Name)
		if header.ModTime.Unix() != 0 || header.Uid != 0 || header.Gid != 0 || header.Uname+header.Gname != "" {
			t.Errorf("%s: time %v, owner %d %d %q %q", header.Name, header.ModTime, header.Uid, header.Gid, header.Uname, header.Gname)
		}
	}
	if len(names) != 7 || !slices.IsSorted(names) {
		t.Errorf("names %q, want the seven files sorted", names)
	}
}

func TestPackRefusesALink(t *testing.T) {
	dir := recorded(t, files())
	if err := os.Symlink("rules.json", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	_, err := Pack(dir, filepath.Join(t.TempDir(), "made-up.tar.gz"))
	if err == nil || !strings.Contains(err.Error(), "link is not a regular file") {
		t.Errorf("error %v", err)
	}
}

// entry is one entry of a made-up archive. Its content is Size times "x",
// unless claimed says to stop after the header.
type entry struct {
	header  tar.Header
	claimed bool
}

func file(name string) entry {
	return entry{header: tar.Header{Name: name, Typeflag: tar.TypeReg, Size: 1, Mode: 0o644}}
}

// archiveOf writes the entries into an archive and gives its name and checksum.
func archiveOf(t testing.TB, entries ...entry) (archive, sum string) {
	t.Helper()
	var text bytes.Buffer
	zipped := gzip.NewWriter(&text)
	out := tar.NewWriter(zipped)
	for _, e := range entries {
		if err := out.WriteHeader(&e.header); err != nil {
			t.Fatal(err)
		}
		if !e.claimed {
			if _, err := out.Write(bytes.Repeat([]byte("x"), int(e.header.Size))); err != nil {
				t.Fatal(err)
			}
		}
	}
	// The tar writer is not closed: it would complain about content that was only claimed.
	out.Flush()
	if err := zipped.Close(); err != nil {
		t.Fatal(err)
	}
	return savedArchive(t, text.Bytes())
}

func savedArchive(t testing.TB, text []byte) (archive, sum string) {
	t.Helper()
	archive = filepath.Join(t.TempDir(), "made-up.tar.gz")
	put(t, filepath.Dir(archive), filepath.Base(archive), string(text))
	_, sum, err := sumFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	return archive, sum
}

func TestUnpackRefuses(t *testing.T) {
	link := func(kind byte) entry {
		return entry{header: tar.Header{Name: "b", Typeflag: kind, Linkname: "a"}}
	}
	huge := entry{header: tar.Header{Name: "b", Typeflag: tar.TypeReg, Size: maxUnpacked}, claimed: true}
	tests := []struct {
		want    string
		entries []entry
	}{
		{`"../x" is not a name`, []entry{file("../x")}},
		{`"a/../x" is not a name`, []entry{file("a/../x")}},
		{`"/x" is not a name`, []entry{file("/x")}},
		{"b is not a regular file", []entry{file("a"), link(tar.TypeSymlink)}},
		{"b is not a regular file", []entry{file("a"), link(tar.TypeLink)}},
		{"file exists", []entry{file("a"), file("a")}},
		// Together with the byte before it, one byte too many.
		{"more than 2147483648 bytes", []entry{file("a"), huge}},
	}
	for _, test := range tests {
		archive, sum := archiveOf(t, test.entries...)
		parent := t.TempDir()
		err := Unpack(archive, sum, filepath.Join(parent, "out"))
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("error %v, want one with %q", err, test.want)
		}
		if left, _ := os.ReadDir(parent); len(left) != 0 {
			t.Errorf("%q: left behind %v", test.want, left)
		}
	}
}

// The checksum says that this is the archive that was named, not that it is whole.
func TestUnpackRefusesACutOffArchive(t *testing.T) {
	whole, _ := archiveOf(t, file("a"), file("b"))
	zipped, err := gzip.NewReader(bytes.NewReader(read(t, whole)))
	if err != nil {
		t.Fatal(err)
	}
	tarred, err := io.ReadAll(zipped)
	if err != nil {
		t.Fatal(err)
	}
	// Each entry is a header and its content, 512 bytes each. The cut is in the second header.
	var cut bytes.Buffer
	again := gzip.NewWriter(&cut)
	if _, err := again.Write(tarred[:1024+100]); err != nil {
		t.Fatal(err)
	}
	if err := again.Close(); err != nil {
		t.Fatal(err)
	}
	archive, sum := savedArchive(t, cut.Bytes())
	parent := t.TempDir()
	err = Unpack(archive, sum, filepath.Join(parent, "out"))
	if err == nil || !strings.Contains(err.Error(), "unexpected EOF") {
		t.Errorf("error %v", err)
	}
	if left, _ := os.ReadDir(parent); len(left) != 0 {
		t.Errorf("left behind %v", left)
	}
}

func TestUnpackRefusesAnArchiveWithAnotherChecksum(t *testing.T) {
	archive, _ := archiveOf(t, file("a"))
	out := filepath.Join(t.TempDir(), "out")
	err := Unpack(archive, "made-up", out)
	if err == nil || !strings.Contains(err.Error(), "want made-up") {
		t.Errorf("error %v", err)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("the folder was made before the checksum was checked")
	}
}

// Unpacking over files that are there would mix two recordings.
func TestUnpackRefusesAFolderThatIsThere(t *testing.T) {
	archive, sum := archiveOf(t, file("a"))
	out := t.TempDir()
	put(t, out, "keep", "")
	err := Unpack(archive, sum, out)
	if err == nil || !strings.Contains(err.Error(), "file exists") {
		t.Errorf("error %v", err)
	}
	if found, err := Files(out); err != nil || len(found) != 1 {
		t.Errorf("the folder now holds %v (%v)", found, err)
	}
}

// Whatever the archive is, Unpack must not panic, and nothing may appear beside
// the folder it unpacks into.
func FuzzUnpack(f *testing.F) {
	for _, name := range []string{"a/b", "../x"} {
		archive, _ := archiveOf(f, file(name))
		f.Add(read(f, archive))
	}
	f.Fuzz(func(t *testing.T, text []byte) {
		archive, sum := savedArchive(t, text)
		parent := t.TempDir()
		err := Unpack(archive, sum, filepath.Join(parent, "out"))
		left, _ := os.ReadDir(parent)
		if err != nil && len(left) != 0 {
			t.Fatalf("refused, but left behind %v", left)
		}
		if err == nil && !slices.EqualFunc(left, []string{"out"}, func(e fs.DirEntry, name string) bool { return e.Name() == name }) {
			t.Fatalf("unpacked, and beside it %v", left)
		}
	})
}

// Half an archive would look like a recording to whoever picks up the files.
func TestPackThatFailsLeavesNoArchive(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read every file")
	}
	dir := recorded(t, files())
	if err := os.Chmod(filepath.Join(dir, "rules.json"), 0); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "made-up.tar.gz")
	if _, err := Pack(dir, archive); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("error %v", err)
	}
	if _, err := os.Stat(archive); err == nil {
		t.Error("an archive was left behind")
	}
}
