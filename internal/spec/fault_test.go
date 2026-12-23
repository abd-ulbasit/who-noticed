package spec

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// write puts text into a file with this name, in a folder of its own.
func write(t *testing.T, name, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// change gives the file with old replaced once by new. It fails when old is not
// there, so that no test passes because it changed nothing.
func change(t *testing.T, path, old, new string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), old) {
		t.Fatalf("%s does not contain %q", path, old)
	}
	return strings.Replace(string(text), old, new, 1)
}

// refused fails unless err names the file and then says why. The path is cut off
// first: it holds the name of the test, which could hold the word looked for.
func refused(t *testing.T, err error, path, says string) {
	t.Helper()
	why, named := "", false
	if err != nil {
		_, why, named = strings.Cut(err.Error(), path+": ")
	}
	if !named || !strings.Contains(why, says) {
		t.Errorf("error is %v, want one that names %s and then says %q", err, path, says)
	}
}

const example = "testdata/faults/02.yaml"

// A whole fault in a few lines, for tests that change more than one line can.
const small = `format: 1
id: a
name: x
breaks: x
inject: {within: 1m, run: x}
check: {asks: x, within: 1m, run: x, works: a, broken: b}
target: ['{job="x"}']
`

func TestReadFaultExample(t *testing.T) {
	f, err := ReadFault(example)
	if err != nil {
		t.Fatal(err)
	}
	if f.Format != 1 || f.ID != "02" || f.Name != "scheduler crash-looping" || !strings.HasPrefix(f.Breaks, "The scheduler") || f.Quiet() {
		t.Errorf("wrong header: %+v", f)
	}
	if f.Inject.Within != time.Minute || !strings.Contains(f.Inject.Run, "--no-such-flag") {
		t.Errorf("wrong inject: %+v", f.Inject)
	}
	if f.Check.Within != 3*time.Minute || f.Check.Asks != "Does a new Pod get a node?" || !strings.Contains(f.Check.Run, "PodScheduled") {
		t.Errorf("wrong check: %+v", f.Check)
	}
	// (?s): the two lines of an answer are matched by one pattern.
	if !f.Check.Works.MatchString("pod/proof-1 created\npod/proof-1 condition met") || f.Check.Works.String()[:4] != "(?s)" {
		t.Errorf("wrong works: %s", f.Check.Works)
	}
	if !f.Check.Broken.MatchString("pod/proof-1 created\nerror: timed out waiting for the condition") {
		t.Errorf("wrong broken: %s", f.Check.Broken)
	}
	if len(f.Target) != 3 || f.Target[2].Text != `{alertname="KubeSchedulerDown"}` || !f.Target[0].Matches(map[string]string{"job": "kube-scheduler"}) {
		t.Errorf("wrong target: %v", f.Target)
	}
	if len(f.Consequences) != 1 || f.Consequences[0].Because == "" || len(f.Consequences[0].Match) != 3 {
		t.Errorf("wrong consequences: %v", f.Consequences)
	}
}

func TestReadFaultRefuses(t *testing.T) {
	tests := []struct{ name, old, new, says string }{
		{"unknown field", "format: 1", "format: 1\nowner: me", "owner"},
		{"unknown field inside", "  within: 1m", "  within: 1m\n  retries: 3", "retries"},
		{"second document", "format: 1", "format: 1\nid: \"02\"\n---\nformat: 1", "second YAML document"},
		{"junk after the document", `cronjob="report"}'`, "cronjob=\"report\"}'\n---\n{", "did not find"},
		{"format 2", "format: 1", "format: 2", "format"},
		{"format 1.5", "format: 1", "format: 1.5", "format"},
		{"no format", "format: 1", "", "format"},
		{"other id", `id: "02"`, `id: "03"`, "file name"},
		{"no name", "name: scheduler crash-looping", "", "name"},
		{"no breaks", "breaks:", "breaks: ''\n#", "breaks"},
		{"no asks", "asks: Does a new Pod get a node?", "asks: ''", "asks"},
		{"inject.within over 5m", "within: 1m", "within: 5m1s", "inject.within"},
		{"inject.within zero", "within: 1m", "within: 0s", "inject.within"},
		{"inject.within a bare number", "within: 1m", "within: 60", "time.Duration"},
		{"check.within over 10m", "within: 3m", "within: 10m1s", "check.within"},
		{"check.within missing", "  within: 3m\n", "", "check.within"},
		{"works does not compile", "works: '", "works: '(", "check.works"},
		{"works matches nothing said", "works: '", "works: 'x*|", "check.works"},
		{"no works", "  works:", "  #", "check.works"},
		{"broken does not compile", "broken: '", "broken: '(", "check.broken"},
		{"broken matches nothing said", "broken: '", "broken: 'x*|", "check.broken"},
		{"open target", `'{job="kube-scheduler"}'`, `'{job=~".*"}'`, "target[0]"},
		{"open consequence", `'{namespace="shop", cronjob="report"}'`, `'{}'`, "consequences[0].match[2]"},
		{"no because", "because: The CronJob makes a new Pod, and it never starts.", "because: ''", "because"},
		{"empty match", "    match:\n", "    match: []\n  - because: x\n    match:\n", "consequences[0]"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := write(t, "02.yaml", change(t, example, test.old, test.new))
			_, err := ReadFault(path)
			refused(t, err, path, test.says)
		})
	}
}

// The YAML library drops a list item with no value, so the list would come out
// shorter than it was written.
func TestReadFaultRefusesAnEmptyListItem(t *testing.T) {
	const second = "  - '{namespace=\"kube-system\", pod=~\"kube-scheduler-.*\"}'\n"
	for _, test := range []struct{ old, new, says string }{
		{second, "  -\n", "target[1] is empty"},
		{second, "  - # " + second[4:], "target[1] is empty"},
		{"    match:\n", "    match:\n      - ~\n", "consequences[0].match[0] is empty"},
		{"consequences:\n", "consequences:\n  - null\n", "consequences[0] is empty"},
	} {
		path := write(t, "02.yaml", change(t, example, test.old, test.new))
		_, err := ReadFault(path)
		refused(t, err, path, test.says)
	}
	// An alias to nothing is just as empty.
	path := write(t, "a.yaml", "consequences: &none\n"+strings.Replace(small, `target: ['{job="x"}']`, `target: [*none, '{job="x"}']`, 1))
	_, err := ReadFault(path)
	refused(t, err, path, "target[0] is empty")
}

func TestReadFaultKeepsEveryConsequence(t *testing.T) {
	path := write(t, "a.yaml", small+`consequences:
  - {because: first, match: ['{job="a"}', '{job="b"}']}
  - {because: second, match: ['{job="c"}']}
`)
	f, err := ReadFault(path)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range f.Consequences {
		for _, s := range c.Match {
			got = append(got, c.Because+" "+s.Text)
		}
	}
	want := []string{`first {job="a"}`, `first {job="b"}`, `second {job="c"}`}
	if len(f.Consequences) != 2 || !slices.Equal(got, want) {
		t.Errorf("read %d consequences %q, want 2: %q", len(f.Consequences), got, want)
	}
}

// "At most" 5m and 10m: the limits themselves are allowed.
func TestReadFaultAllowsTheLongestTimes(t *testing.T) {
	path := write(t, "02.yaml", change(t, example, "within: 1m", "within: 5m"))
	path = write(t, "02.yaml", change(t, path, "within: 3m", "within: 10m"))
	f, err := ReadFault(path)
	if err != nil {
		t.Fatal(err)
	}
	if f.Inject.Within != 5*time.Minute || f.Check.Within != 10*time.Minute {
		t.Errorf("within is %v and %v, want 5m and 10m", f.Inject.Within, f.Check.Within)
	}
}

func TestReadFaultRefusesEmptyParts(t *testing.T) {
	for _, test := range []struct{ old, new, says string }{
		{"inject: {within: 1m, run: x}", `inject: {within: 1m, run: " "}`, "inject.run"},
		{"run: x, works", `run: "", works`, "check.run"},
		{`target: ['{job="x"}']`, "target: []", "at least one target"},
	} {
		path := write(t, "a.yaml", change(t, write(t, "a.yaml", small), test.old, test.new))
		_, err := ReadFault(path)
		refused(t, err, path, test.says)
	}
}

// A fault that is not the quiet run needs all of inject, check and target.
func TestReadFaultRefusesMissingParts(t *testing.T) {
	text, err := os.ReadFile(example)
	if err != nil {
		t.Fatal(err)
	}
	parts := []string{"inject:", "check:", "target:", "consequences:"}
	for i, part := range parts[:3] {
		from, to := strings.Index(string(text), part), strings.Index(string(text), parts[i+1])
		path := write(t, "02.yaml", string(text[:from])+string(text[to:]))
		if _, err := ReadFault(path); err == nil || !strings.Contains(err.Error(), "needs inject, check and at least one target") {
			t.Errorf("without %s the error is %v", part, err)
		}
	}
}

func TestReadFaultQuiet(t *testing.T) {
	const quiet = "testdata/faults/quiet.yaml"
	f, err := ReadFault(quiet)
	if err != nil {
		t.Fatal(err)
	}
	if !f.Quiet() || f.Inject != nil || f.Check != nil || f.Target != nil || f.Consequences != nil {
		t.Errorf("not quiet: %+v", f)
	}
	for _, extra := range []string{
		"inject: {within: 1m, run: x}",
		"check: {asks: x, within: 1m, run: x, works: a, broken: b}",
		`target: ['{job="x"}']`,
		`consequences: [{because: x, match: ['{job="x"}']}]`,
	} {
		path := write(t, "quiet.yaml", change(t, quiet, "format: 1", "format: 1\n"+extra))
		if _, err := ReadFault(path); err == nil || !strings.Contains(err.Error(), "quiet run has no") {
			t.Errorf("with %q the error is %v", extra, err)
		}
	}
}

func TestReadFaultRefusesWhatIsNoFile(t *testing.T) {
	for _, path := range []string{write(t, "02.yaml", ""), "testdata/no-such.yaml"} {
		if _, err := ReadFault(path); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("ReadFault(%s): error is %v", path, err)
		}
	}
}

func TestReadFaults(t *testing.T) {
	faults, err := ReadFaults("testdata/faults")
	if err != nil {
		t.Fatal(err)
	}
	if len(faults) != 2 || faults[0].ID != "02" || faults[1].ID != "quiet" {
		t.Errorf("read %+v, want 02 and quiet", faults)
	}
	// By id, not by file name: "a-b.yaml" sorts before "a.yaml".
	dir := t.TempDir()
	for _, id := range []string{"a-b", "a"} {
		text := strings.Replace(small, "id: a", "id: "+id, 1)
		if err := os.WriteFile(filepath.Join(dir, id+".yaml"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if faults, err = ReadFaults(dir); err != nil || len(faults) != 2 || faults[0].ID != "a" {
		t.Errorf("read %+v, %v, want a then a-b", faults, err)
	}
	// Every file is read, so a stray one is an error and nothing is skipped.
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFaults(dir); err == nil || !strings.Contains(err.Error(), "notes.txt") {
		t.Errorf("with a stray file the error is %v", err)
	}
	if _, err := ReadFaults("testdata/no-such"); err == nil {
		t.Error("a folder that is not there was read")
	}
}
