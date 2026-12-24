package blindspot

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// All files here are made up, in the form of theirs.

const faultFile = "id: made-up\nrunbook: a field that is not used\nrelevant:\n  - alertname: MadeUp.*\n"

// resultFile is a result file in which the old text is changed to the new one.
func resultFile(old, changed string) string {
	text := `{"fault": "made-up", "status": "valid", "outcome": "caught", "first_relevant_alert": "MadeUpDown",
 "harm_after_t0_s": 7, "seconds_after_harm": 93.5, "not_used": [1]}`
	return strings.Replace(text, old, changed, 1)
}

// folder writes the files and a list that names them with their checksums. A
// file of the list is "fault set path text".
func folder(t *testing.T, files ...[4]string) (dir, list string) {
	t.Helper()
	dir = t.TempDir()
	rows := "# a comment\nfault\tset\tpath\tsha256\n"
	for _, f := range files {
		path := filepath.Join(dir, f[2])
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(f[3]), 0o644); err != nil {
			t.Fatal(err)
		}
		rows += fmt.Sprintf("%s\t%s\t%s\t%x\n", f[0], f[1], f[2], sha256.Sum256([]byte(f[3])))
	}
	list = filepath.Join(dir, "list.tsv")
	if err := os.WriteFile(list, []byte(rows), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, list
}

func TestRead(t *testing.T) {
	dir, list := folder(t,
		[4]string{"92", "-", "faults/b.yaml", faultFile},
		[4]string{"92", "first-set", "results/b-1.json", resultFile("", "")},
		[4]string{"91", "first-set", "results/a-1.json", resultFile("caught", "fired, not delivered")},
		[4]string{"91", "first-set", "results/a-2.json", resultFile("caught", "missed")},
		[4]string{"91", "first-set", "results/a-3.json", resultFile("caught", "pending only")},
		[4]string{"91", "second-set", "results/a-4.json",
			`{"fault": "made-up", "status": "invalid: no harm"}`},
		[4]string{"91", "-", "faults/a.yaml", faultFile},
		// The rule file has no fault, and this program does not read it.
		[4]string{"-", "second-set", "rules/made-up.yml", "not read"})
	cases, err := Read(dir, list)
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 2 || cases[0].Fault != "91" || cases[1].Fault != "92" {
		t.Fatalf("got %v, want the faults 91 and 92", cases)
	}
	c := cases[0]
	if sets := slices.Sorted(maps.Keys(c.Trials)); !slices.Equal(sets, []string{"first-set", "second-set"}) {
		t.Fatalf("sets %q", sets)
	}
	want := []Trial{{Valid: true, Fired: true, Alert: "MadeUpDown", After: 100*time.Second + 500*time.Millisecond},
		quiet, quiet}
	if !slices.Equal(c.Trials["first-set"], want) || !slices.Equal(c.Trials["second-set"], []Trial{invalid}) {
		t.Errorf("trials %+v", c.Trials)
	}
	if !c.Relevant.has(map[string]string{"alertname": "MadeUpDown"}) {
		t.Error("the relevant list was not read")
	}
}

func TestReadRefuses(t *testing.T) {
	fault := [4]string{"91", "-", "faults/a.yaml", faultFile}
	trial := func(text string) [4]string { return [4]string{"91", "first-set", "results/a-1.json", text} }
	theirs := func(text string) [][4]string { return [][4]string{fault, trial(text)} }
	ofFault := func(text string) [][4]string {
		return [][4]string{{"91", "-", "faults/a.yaml", text}, trial(resultFile("", ""))}
	}
	for _, test := range []struct {
		name, words string
		files       [][4]string
	}{
		{"not JSON", "a-1.json", theirs("{")},
		{"an unknown status", "a-1.json: unknown status", theirs(resultFile("valid", "good"))},
		{"no status", "a-1.json: unknown status", theirs(resultFile(`"status"`, `"other"`))},
		{"an unknown outcome", "a-1.json: unknown outcome", theirs(resultFile("caught", "seen"))},
		{"no outcome", "a-1.json: unknown outcome", theirs(resultFile(`"outcome"`, `"other"`))},
		{"another fault", "a-1.json: its fault", theirs(resultFile(`"made-up"`, `"other"`))},
		{"no fault", "a-1.json: its fault", theirs(resultFile(`"fault"`, `"other"`))},
		{"no first alert", "a-1.json: fired, but first_relevant_alert",
			theirs(resultFile(`"MadeUpDown"`, "null"))},
		{"an empty first alert", "a-1.json: fired, but first_relevant_alert", theirs(resultFile("MadeUpDown", ""))},
		{"no time of the harm", "a-1.json: harm_after_t0_s", theirs(resultFile("harm_after_t0_s", "other"))},
		{"no time after the harm", "a-1.json: seconds_after_harm", theirs(resultFile("93.5", "null"))},
		{"a time that is not a number", "a-1.json", theirs(resultFile("93.5", `"93"`))},
		{"a time of more than a day", "a-1.json: seconds_after_harm", theirs(resultFile("93.5", "86401"))},
		{"a fault file that is not YAML", "a.yaml", ofFault("relevant: [")},
		{"a fault file without an id", "a.yaml", ofFault("relevant: [{alertname: x}]")},
		{"a fault file without a list", "a.yaml", ofFault("id: made-up")},
		{"an entry with another key", "a.yaml", ofFault("id: made-up\nrelevant: [{label: {a: b}}]")},
		{"a name that is no pattern", "a.yaml", ofFault("id: made-up\nrelevant: [{alertname: 'MadeUp('}]")},
		{"a label that is no pattern", "a.yaml", ofFault("id: made-up\nrelevant: [{labels: {a: 'MadeUp('}}]")},
		// A pattern alone, and none in brackets: \Q takes the closing ones as text.
		{"a pattern that does not fit in brackets", "a.yaml",
			ofFault("id: made-up\nrelevant: [{alertname: 'MadeUp\\Q'}]")},
		{"a result without a fault file", "no fault file", [][4]string{trial(resultFile("", ""))}},
		{"a fault file without results", "no result file", [][4]string{fault}},
		{"no line of a fault", "names no fault", [][4]string{{"-", "first-set", "rules/x.yml", "x"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir, list := folder(t, test.files...)
			_, err := Read(dir, list)
			if err == nil || !strings.Contains(err.Error(), test.words) {
				t.Fatalf("got %v, want an error with %q", err, test.words)
			}
			// No error may hold a value of their files, because it could show a
			// result. The folder is taken out first: its name has random digits.
			said := strings.ReplaceAll(err.Error(), dir, "")
			for _, value := range []string{"MadeUp", "made-up", "caught", "seen", "good", "93", "86401"} {
				if strings.Contains(said, value) {
					t.Errorf("the error holds %q, which is a value of their files: %s", value, said)
				}
			}
		})
	}
}

func TestReadRefusesAChangedFileAndABadList(t *testing.T) {
	dir, list := folder(t, [4]string{"91", "-", "faults/a.yaml", faultFile},
		[4]string{"91", "first-set", "results/a-1.json", resultFile("", "")})
	path := filepath.Join(dir, "results/a-1.json")
	// Still a file that would be read. Only the checksum can tell.
	if err := os.WriteFile(path, []byte(resultFile("93.5", "94")), 0o644); err != nil {
		t.Fatal(err)
	}
	check := func(dir, list, words string) {
		t.Helper()
		if _, err := Read(dir, list); err == nil || !strings.Contains(err.Error(), words) {
			t.Errorf("got %v, want an error with %q", err, words)
		}
	}
	check(dir, list, "a-1.json: its sha256 is not the one in")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	check(dir, list, "a-1.json: open ")
	check(dir, filepath.Join(dir, "none.tsv"), "read the list of their files")
	if err := os.WriteFile(list, []byte("91\tfirst-set\tresults/a-1.json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	check(dir, list, "not four columns")
}

// Every word that their program writes, and what it makes of a trial. Only a
// valid trial has to have an outcome.
func TestParseResultKnowsTheirWords(t *testing.T) {
	down := func(after time.Duration) Trial {
		return Trial{Valid: true, Fired: true, Alert: "MadeUpDown", After: after}
	}
	as := down(100*time.Second + 500*time.Millisecond) // harm at 7 s, and 93.5 s after it
	for _, test := range []struct {
		old, changed string
		want         Trial
	}{
		{"caught", "caught", as},
		{"caught", "fired, not delivered", as},
		{"caught", "pending only", quiet},
		{"caught", "missed", quiet},
		{`"valid"`, `"invalid: setup"`, invalid},
		{`"valid"`, `"invalid: harm"`, invalid},
		{`"valid"`, `"invalid: receiver"`, invalid},
		{`"valid"`, `"invalid: baseline"`, invalid},
		{`"valid"`, `"invalid: inject"`, invalid},
		{`"valid", "outcome": "caught",`, `"invalid: no harm",`, invalid},
		// A day is still a time. An alert may also come before their harm.
		{"93.5", "86400", down(oneDay + 7*time.Second)},
		{"93.5", "-2", down(5 * time.Second)},
	} {
		got, err := parseResult([]byte(resultFile(test.old, test.changed)), "made-up")
		if err != nil || got != test.want {
			t.Errorf("%s: got %+v and %v, want %+v", test.changed, got, err, test.want)
		}
	}
}

// Their files are not ours, so whatever is in them must give a value that
// Compare can use, or an error, and never a crash.
func FuzzParse(f *testing.F) {
	f.Add([]byte(resultFile("", "")))
	f.Add([]byte(resultFile("93.5", "-1e308")))
	f.Add([]byte(faultFile))
	f.Add([]byte("id: x\nrelevant: [{alertname: 'a|b', labels: {c: ''}}]"))
	f.Fuzz(func(t *testing.T, text []byte) {
		if trial, err := parseResult(text, "made-up"); err == nil {
			if trial.Fired && (!trial.Valid || trial.Alert == "" || trial.After.Abs() > 2*oneDay) {
				t.Errorf("a trial that cannot be: %+v from %q", trial, text)
			}
		}
		if id, relevant, err := parseFault(text); err == nil {
			if id == "" || len(relevant) == 0 {
				t.Errorf("an empty fault file passed: %q", text)
			}
			relevant.has(map[string]string{"alertname": string(text)})
		}
	})
}
