package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Each line that can be changed, once for each change, in the order they are found.
func TestMutants(t *testing.T) {
	source := `package p

var on = true

func f(a, b int, x, y bool) (n int) {
	if a == b && !x || a != b {
		n += a - b
	}
	for a < b || a <= 0 {
		a++
	}
	for a > 9 || a >= 8 {
		b--
		n -= b + a
	}
	switch {
	case a > b:
		a++
	}
	y = true && false
	return
}
`
	var got []string
	for _, m := range mutantsOf("p", "p.go", []byte(source)) {
		got = append(got, m.after)
	}
	want := []string{
		"var on = false",
		"if a == b && !x || a != b { return;",
		"if a == b && !x && a != b {", // || becomes &&
		"if a == b || !x || a != b {", // && becomes ||
		"if a != b && !x || a != b {",
		"if a == b && x || a != b {",
		"if a == b && !x || a == b {",
		"n -= a - b",
		"n += a + b",
		"for a < b && a <= 0 {",
		"for a <= b || a <= 0 {",
		"for a < b || a < 0 {",
		"a--",
		"for a > 9 && a >= 8 {",
		"for a >= 9 || a >= 8 {",
		"for a > 9 || a > 8 {",
		"b++",
		"n += b + a",
		"n -= b - a",
		"case a >= b:",
		"a--",
		"y = true || false",
		"y = false && false",
		"y = true && true",
	}
	if !slices.Equal(got, want) {
		t.Errorf("changes:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Every if body gets a return, also in a method and after an else, whatever the
// function around it has to give.
func TestEarlyReturn(t *testing.T) {
	source := `package p

func a(x bool) (int, []string) {
	if x {
		use()
	}
	f := func() error {
		if x {
			use()
		}
		return nil
	}
	if x { return 1, nil } // a return with values: one before it still changes something
	return 1, nil
}

func (t T) b(x bool) (n int) {
	if x {
		n = 1
	}
	if x {
		return // a return before this one would change nothing
	}
	if x {
		use()
	} else if !x {
		use()
	}
	return
}
`
	var got []string
	for _, m := range mutantsOf("p", "p.go", []byte(source)) {
		got = append(got, m.function+": "+m.after)
	}
	want := []string{
		"a: if x { return *new(int), *new([]string);",
		"a: if x { return *new(error);",
		"a: if x { return *new(int), *new([]string); return 1, nil } // a return with values: one before it still changes something",
		"b: if x { return;",
		"b: if x { return;",
		"b: } else if !x { return;",
		"b: } else if x {",
	}
	if !slices.Equal(got, want) {
		t.Errorf("changes %q, want %q", got, want)
	}
}

// module writes a throwaway module with one package and the list of allowed survivors.
func module(t *testing.T, code, test, allowed string) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, map[string]string{
		"go.mod":                      "module toy\n\ngo 1.26\n",
		"p/p.go":                      "package p\n\n" + code,
		"p/p_test.go":                 "package p\n\nimport \"testing\"\n\n" + test,
		"scripts/mutants-allowed.txt": allowed,
	})
	return root
}

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const (
	adult    = "func Adult(age int) bool { return age >= 18 }\n"
	at18     = "\tif !Adult(18) {\n\t\tt.Error(18)\n\t}\n"
	at17     = "\tif Adult(17) {\n\t\tt.Error(17)\n\t}\n"
	survivor = "p p.go:Adult func Adult(age int) bool { return age >= 18 } becomes func Adult(age int) bool { return age > 18 }"
)

// Two methods of one name with an equal line: their mutants have one key.
const (
	twice = "type A struct{}\n\ntype B struct{}\n\n" +
		"func (A) Adult(age int) bool {\n\treturn age >= 18\n}\n\n" +
		"func (B) Adult(age int) bool {\n\treturn age >= 18\n}\n"
	not18     = "\tif !(A{}).Adult(19) || !(B{}).Adult(19) || (A{}).Adult(17) || (B{}).Adult(17) {\n\t\tt.Error()\n\t}\n"
	equalLine = "p p.go:Adult return age >= 18 becomes return age > 18 | a reason\n"
)

func testOf(body string) string { return "func Test(t *testing.T) {\n" + body + "}\n" }

func TestRun(t *testing.T) {
	// i-- never reaches n, so without the time limit this mutant would run for ever.
	count := "func Count(n int) (c int) {\n\tfor i := 0; i < n; i++ {\n\t\tc = i + 1\n\t}\n\treturn c\n}\n"
	countTest := testOf("\tif Count(3) != 3 {\n\t\tt.Error(Count(3))\n\t}\n")
	join := "func Join(a, b string) string { return a + b }\n"
	joinTest := testOf("\tif Join(\"a\", \"b\") != \"ab\" {\n\t\tt.Error()\n\t}\n")

	for name, c := range map[string]struct {
		code, test, allowed string
		printed, fails      string
	}{
		"all killed":               {adult, testOf(at18 + at17), "", "1 mutants: 1 killed, 0 survived", ""},
		"an assertion removed":     {adult, testOf(at17), "", "survived: " + survivor, "1 not allowed"},
		"allowed, with a reason":   {adult, testOf(at17), "# why\n\n" + survivor + " | a reason\n", "1 survived (1 allowed)", ""},
		"a line, but killed":       {adult, testOf(at18 + at17), survivor + " | a reason\n", "no such survivor: " + survivor, "1 lines of the list"},
		"one line, two survivors":  {twice, testOf(not18), equalLine, "2 survived (1 allowed)", "1 not allowed"},
		"two lines, two survivors": {twice, testOf(not18), equalLine + equalLine, "2 survived (2 allowed)", ""},
		"a package not given":      {adult, testOf(at18 + at17), "q q.go:F a becomes b | a reason\n", "no such survivor: q q.go", "1 lines of the list"},
		"allowed without a reason": {adult, testOf(at17), survivor + " | \n", "", "want \"mutant | reason\""},
		"never ends":               {count, countTest, "", "3 mutants: 3 killed", ""},
		"does not compile":         {join, joinTest, "", "0 killed, 0 survived (0 allowed), 1 did not compile", ""},
		"tests fail as they are":   {adult, testOf("\tt.Error()\n"), "", "", "without any change"},
		"nothing to change":        {"func F() {}\n", testOf(""), "", "", "no mutant"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var out strings.Builder
			start := time.Now()
			err := run(module(t, c.code, c.test, c.allowed), []string{"p"}, 5*time.Second, &out)
			if took := time.Since(start); took > time.Minute {
				t.Errorf("took %v: a mutant ran past the time limit", took)
			}
			if !strings.Contains(out.String(), c.printed) {
				t.Errorf("printed %q, want it to hold %q", out.String(), c.printed)
			}
			switch {
			case c.fails == "" && err != nil:
				t.Error(err)
			case c.fails != "" && (err == nil || !strings.Contains(err.Error(), c.fails)):
				t.Errorf("error %v, want one with %q", err, c.fails)
			}
		})
	}
}

// CI tries the mutants in two parts, side by side. A mutant that neither part
// tries, or an allowance that neither judges, would be a hole that nothing shows.
func TestRunInParts(t *testing.T) {
	// Nothing is asserted, so every mutant survives and is printed by name.
	three := "func A(x, y bool) bool { return x && y }\n" +
		"func B(x, y bool) bool { return x || y }\n" +
		"func C(x, y int) int { return x + y }\n"
	for name, c := range map[string]struct {
		code, test, allowed string
		said                int // how often the two parts name what one run names
		fails               int // of the two parts, how many fail
	}{
		"survivors in both parts": {three, testOf(""), "", 1, 2},
		"a survivor in one part":  {adult, testOf(at17), "", 1, 1},
		"an allowance for it":     {adult, testOf(at17), survivor + " | a reason\n", 1, 0},
		"a line, but killed":      {adult, testOf(at18 + at17), survivor + " | a reason\n", 1, 1},
		"a line without a mutant": {adult, testOf(at18 + at17), "q q.go:F a becomes b | a reason\n", 2, 2},
		// Both mutants of one name are in one part, or each part would use the line up.
		"one line, two of a name":  {twice, testOf(not18), equalLine, 1, 1},
		"two lines, two of a name": {twice, testOf(not18), equalLine + equalLine, 1, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := module(t, c.code, c.test, c.allowed)
			// named gives the lines about single mutants, and whether the run failed.
			named := func(args ...string) ([]string, bool) {
				var out strings.Builder
				err := run(root, append(args, "p"), 5*time.Second, &out)
				var found []string
				for line := range strings.Lines(out.String()) {
					if !strings.Contains(line, "mutants") {
						found = append(found, line)
					}
				}
				return found, err != nil
			}
			whole, _ := named()
			first, firstFailed := named("-part", "1/2")
			second, secondFailed := named("-part", "2/2")
			both := slices.Sorted(slices.Values(append(first, second...)))
			want := slices.Sorted(slices.Values(slices.Repeat(whole, c.said)))
			if !slices.Equal(both, want) {
				t.Errorf("the two parts printed %q, want %q", both, want)
			}
			fails := 0
			for _, failed := range []bool{firstFailed, secondFailed} {
				if failed {
					fails++
				}
			}
			if fails != c.fails {
				t.Errorf("%d parts failed, want %d", fails, c.fails)
			}
		})
	}
}

// A part says how many mutants are its own, so that a log shows that the parts
// add up to all of them.
func TestRunSaysItsShare(t *testing.T) {
	code := "func A(x, y bool) bool { return x && y }\nfunc B(x, y bool) bool { return x || y }\n" +
		"func C(x, y int) int { return x + y }\n"
	root := module(t, code, testOf(""), "")
	for part, want := range map[string]string{"1/2": "part 1/2: 2 of 3 mutants\n", "2/2": "part 2/2: 1 of 3 mutants\n"} {
		var out strings.Builder
		_ = run(root, []string{"-part", part, "p"}, 5*time.Second, &out)
		if !strings.Contains(out.String(), want) {
			t.Errorf("printed %q, want it to hold %q", out.String(), want)
		}
	}
}

func TestRunRefusesAPart(t *testing.T) {
	root := module(t, adult, testOf(at18+at17), "")
	for _, part := range []string{"0/2", "3/2", "1", "x/2", "1/x", "1/0", "1/2/3", ""} {
		err := run(root, []string{"-part", part, "p"}, 5*time.Second, &strings.Builder{})
		if err == nil || !strings.Contains(err.Error(), "want n/m") {
			t.Errorf("-part %q: error %v, want one that wants n/m", part, err)
		}
	}
}

func TestRunNeedsAPackage(t *testing.T) {
	root := module(t, adult, testOf(at18+at17), "")
	for name, packages := range map[string][]string{"none": nil, "one that is not there": {"q"}} {
		if err := run(root, packages, 5*time.Second, &strings.Builder{}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// A mutant that is left out fails nothing, so the total must hold every file of
// every package.
func TestRunTakesEveryFile(t *testing.T) {
	root := module(t, adult, testOf(at18+at17), "")
	header := "import \"testing\"\n\n"
	write(t, root, map[string]string{
		"p/second.go":      "package p\n\nfunc Not(x bool) bool { return !x }\n",
		"p/second_test.go": "package p\n\n" + header + "func TestNot(t *testing.T) {\n\tif Not(true) {\n\t\tt.Error()\n\t}\n}\n",
		"q/q.go":           "package q\n\nfunc Sum(a, b int) int { return a + b }\n",
		"q/q_test.go":      "package q\n\n" + header + testOf("\tif Sum(2, 1) != 3 {\n\t\tt.Error()\n\t}\n"),
	})
	var out strings.Builder
	if err := run(root, []string{"p", "q"}, 5*time.Second, &out); err != nil {
		t.Error(err)
	}
	if !strings.Contains(out.String(), "3 mutants: 3 killed") {
		t.Errorf("printed %q, want 3 mutants, all killed", out.String())
	}
}

// A go that cannot try a mutant must stop the run: nothing was checked.
func TestRunStopsWhenGoFails(t *testing.T) {
	root := module(t, adult, testOf(at18+at17), "")
	bin := t.TempDir()
	// Only the runs with a mutant have -overlay.
	script := "#!/bin/sh\ncase \"$*\" in *-overlay=*) echo 'write: no space left on device'; exit 1 ;; esac\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	err := run(root, []string{"p"}, 5*time.Second, &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "no space left on device") {
		t.Errorf("error %v, want the one of go", err)
	}
}

func TestReportNeedsAnOutcome(t *testing.T) {
	err := report(&strings.Builder{}, []mutant{{}, {}}, []outcome{killed, 0}, map[string]int{})
	if err == nil || !strings.Contains(err.Error(), "1 mutants without an outcome") {
		t.Errorf("error %v, want one for the mutant without an outcome", err)
	}
}

// A failure of go that is not a test result must not count as a killed mutant.
func TestJudge(t *testing.T) {
	failed := &os.PathError{Op: "any", Err: os.ErrInvalid}
	for name, c := range map[string]struct {
		output string
		err    error
		want   outcome
		bad    bool
	}{
		"passed":       {"ok  \ttoy/p\t0.1s\n", nil, survived, false},
		"test failed":  {"--- FAIL: Test\nFAIL\ntoy/p\nFAIL\ttoy/p\t0.015s\n", failed, killed, false},
		"code refused": {"# toy/p\np/p.go:3:9: invalid operation\nFAIL\ttoy/p [build failed]\n", failed, notCompiled, false},
		"disk full":    {"# toy/p\nwrite: no space left on device\nFAIL\ttoy/p [build failed]\n", failed, 0, true},
		"no module":    {"FAIL\t./q [setup failed]\n", failed, 0, true},
		"no go":        {"", failed, 0, true},
	} {
		got, err := judge([]byte(c.output), c.err)
		if (err != nil) != c.bad || got != c.want {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
}
