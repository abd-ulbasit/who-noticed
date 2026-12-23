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
	y = true && false
	return
}
`
	var got []string
	for _, m := range mutantsOf("p", "p.go", []byte(source)) {
		got = append(got, m.after)
	}
	want := []string{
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
		"y = true || false",
		"y = false && false",
		"y = true && true",
	}
	if !slices.Equal(got, want) {
		t.Errorf("changes:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Every if body gets a return, whatever the function around it has to give.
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
	return 1, nil
}

func b(x bool) (n int) {
	if x {
		n = 1
	}
	if x {
		return // a return before this one would change nothing
	}
	return
}
`
	var got []string
	for _, m := range mutantsOf("p", "p.go", []byte(source)) {
		got = append(got, m.function+": "+m.after)
	}
	want := []string{"a: if x { return *new(int), *new([]string);", "a: if x { return *new(error);", "b: if x { return;"}
	if !slices.Equal(got, want) {
		t.Errorf("changes %q, want %q", got, want)
	}
}

// module writes a throwaway module with one package and the list of allowed survivors.
func module(t *testing.T, code, test, allowed string) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range map[string]string{
		"go.mod":                      "module toy\n\ngo 1.26\n",
		"p/p.go":                      "package p\n\n" + code,
		"p/p_test.go":                 "package p\n\nimport \"testing\"\n\n" + test,
		"scripts/mutants-allowed.txt": allowed,
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const (
	adult    = "func Adult(age int) bool { return age >= 18 }\n"
	at18     = "\tif !Adult(18) {\n\t\tt.Error(18)\n\t}\n"
	at17     = "\tif Adult(17) {\n\t\tt.Error(17)\n\t}\n"
	survivor = "p p.go:Adult func Adult(age int) bool { return age >= 18 } becomes func Adult(age int) bool { return age > 18 }"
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
		"one line, one survivor":   {adult, testOf(at18 + at17), survivor + " | a reason\n", "no such survivor: " + survivor, "1 lines of the list"},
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

func TestRunNeedsAPackage(t *testing.T) {
	root := module(t, adult, testOf(at18+at17), "")
	for name, packages := range map[string][]string{"none": nil, "one that is not there": {"q"}} {
		if err := run(root, packages, 5*time.Second, &strings.Builder{}); err == nil {
			t.Errorf("%s: no error", name)
		}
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
