package replay

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// writeSet puts rule files into a new folder.
func writeSet(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const groupA = `groups:
- name: a
  rules:
  - record: job:up:sum
    expr: sum by (job) (up)
  - alert: Down
    expr: job:up:sum == 0
`

const groupB = `groups:
- name: b
  rules:
  - alert: Gone
    expr: absent(up)
- name: c
  rules:
  - alert: Gone
    expr: absent(up{job="x"})
`

func TestReadSet(t *testing.T) {
	set, err := ReadSet(writeSet(t, map[string]string{"b.yaml": groupB, "a.yaml": groupA, "notes.txt": "not a rule file"}))
	if err != nil {
		t.Fatal(err)
	}
	want := []result.SetRule{
		{ID: "a.yaml/a/0", Expr: "sum by (job) (up)", Record: "job:up:sum"},
		{ID: "a.yaml/a/1", Expr: "job:up:sum == 0"},
		{ID: "b.yaml/b/0", Expr: "absent(up)"},
		{ID: "b.yaml/c/0", Expr: `absent(up{job="x"})`},
	}
	if !reflect.DeepEqual(set.Rules, want) {
		t.Errorf("rules %+v\nwant %+v", set.Rules, want)
	}
	if !reflect.DeepEqual(set.Files, []string{"a.yaml", "b.yaml"}) {
		t.Errorf("files %v", set.Files)
	}
	// From the shell, in the folder of the two files: shasum -a 256 *.yaml | shasum -a 256
	const sum = "91917daa02b4892ef162e875932739df272f1685e6d3b608b6a75af1b4194c76"
	if set.SHA256 != sum {
		t.Errorf("sha256 %s, want %s", set.SHA256, sum)
	}
}

func TestReadSetRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"no rule file":            {map[string]string{"notes.txt": ""}, "no *.yaml file"},
		"a file it would skip":    {map[string]string{"a.yaml": groupA, "b.yml": groupB}, "b.yml"},
		"a second document":       {map[string]string{"a.yaml": groupA + "---\n" + groupB}, "second YAML document"},
		"an unknown field":        {map[string]string{"a.yaml": "groups:\n- name: a\n  rule: []\n"}, "a.yaml"},
		"a query that is not one": {map[string]string{"a.yaml": strings.Replace(groupA, "== 0", "== (", 1)}, "a.yaml"},
		"no rules in any file":    {map[string]string{"a.yaml": "groups: []\n"}, "no rules"},
	} {
		_, err := ReadSet(writeSet(t, c.files))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want one with %q", name, err, c.want)
		}
	}
}
