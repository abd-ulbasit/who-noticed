package recording

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repository makes a folder with the files that the checksum of the bed is about.
func repository(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	put(t, dir, "bed/values.yaml", "abc")
	put(t, dir, "bed/deeper/kind.yaml", "")
	put(t, dir, "bed/facts.txt", "made-up facts")
	// The bed is not only YAML, and "facts" inside a name leaves nothing out.
	put(t, dir, "bed/up.sh", "abc")
	put(t, dir, "bed/chart.env", "")
	put(t, dir, "bed/artifacts.yaml", "")
	put(t, dir, "scripts/tools.txt", "")
	put(t, dir, "scripts/get-tools.sh", "abc")
	put(t, dir, "scripts/check-text.sh", "made-up check")
	return dir
}

func bedSum(t testing.TB, root string) string {
	t.Helper()
	sum, err := BedSHA256(root)
	if err != nil {
		t.Fatal(err)
	}
	return sum
}

// The same as, in the folder made by repository:
//
//	shasum -a 256 bed/values.yaml bed/deeper/kind.yaml bed/up.sh bed/chart.env bed/artifacts.yaml \
//		scripts/tools.txt scripts/get-tools.sh | LC_ALL=C sort | shasum -a 256
func TestBedChecksumIsOverSortedLines(t *testing.T) {
	const want = "860cdc2fe829311260ca2950055cca3bf6a540d4182cdc7a8ea53163fb069e57"
	if got := bedSum(t, repository(t)); got != want {
		t.Errorf("checksum %s, want %s", got, want)
	}
}

func TestBedChecksumNoticesEveryChange(t *testing.T) {
	remove := func(root, name string) { os.Remove(filepath.Join(root, name)) }
	rename := func(root, from, to string) { os.Rename(filepath.Join(root, from), filepath.Join(root, to)) }
	changes := map[string]func(root string){
		"a file of the bed changed":  func(root string) { put(t, root, "bed/values.yaml", "abd") },
		"a deeper file changed":      func(root string) { put(t, root, "bed/deeper/kind.yaml", "x") },
		"a script of the bed":        func(root string) { put(t, root, "bed/up.sh", "abd") },
		"a file added":               func(root string) { put(t, root, "bed/new.yaml", "") },
		"a file removed":             func(root string) { remove(root, "bed/deeper/kind.yaml") },
		"a file renamed":             func(root string) { rename(root, "bed/values.yaml", "bed/other.yaml") },
		"the pins of the tools":      func(root string) { put(t, root, "scripts/tools.txt", "x") },
		"the script that gets tools": func(root string) { put(t, root, "scripts/get-tools.sh", "abd") },
	}
	for name, change := range changes {
		root := repository(t)
		before := bedSum(t, root)
		change(root)
		if bedSum(t, root) == before {
			t.Errorf("%s: the checksum stayed the same", name)
		}
	}
}

// facts.* counts the rules and changes nothing in the cluster. Other scripts are not part of the bed.
func TestBedChecksumLeavesOutFactsAndOtherScripts(t *testing.T) {
	root := repository(t)
	before := bedSum(t, root)
	put(t, root, "bed/facts.txt", "other facts")
	put(t, root, "bed/facts.sh", "new")
	put(t, root, "scripts/check-text.sh", "another check")
	if bedSum(t, root) != before {
		t.Error("the checksum changed")
	}
}

func TestBedChecksumRefuses(t *testing.T) {
	tests := []struct {
		want   string
		change func(root string)
	}{
		{"bed", func(root string) { os.RemoveAll(filepath.Join(root, "bed")) }},
		{"tools.txt", func(root string) { os.Remove(filepath.Join(root, "scripts/tools.txt")) }},
		{"link is not a regular file", func(root string) { os.Symlink("values.yaml", filepath.Join(root, "bed/link")) }},
	}
	for _, test := range tests {
		root := repository(t)
		test.change(root)
		_, err := BedSHA256(root)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("error %v, want one with %q", err, test.want)
		}
	}
}
