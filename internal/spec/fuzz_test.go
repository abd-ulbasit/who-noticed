package spec

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
)

// writeFault writes a fault as a fault file. Every text is quoted with %q,
// which YAML reads back: yaml.Marshal cannot read back some strings it wrote.
func writeFault(f Fault) string {
	var out strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&out, format+"\n", args...) }
	line("format: %d\nid: %q\nname: %q\nbreaks: %q", f.Format, f.ID, f.Name, f.Breaks)
	if c := f.Check; c != nil {
		works, broken := strings.TrimPrefix(c.Works.String(), "(?s)"), strings.TrimPrefix(c.Broken.String(), "(?s)")
		line("inject: {within: %s, run: %q}", f.Inject.Within, f.Inject.Run)
		line("check: {asks: %q, within: %s, run: %q, works: %q, broken: %q}", c.Asks, c.Within, c.Run, works, broken)
		line("target:")
		for _, s := range f.Target {
			line("- %q", s.Text)
		}
		line("consequences:")
		for _, c := range f.Consequences {
			line("- because: %q\n  match:", c.Because)
			for _, s := range c.Match {
				line("  - %q", s.Text)
			}
		}
	}
	return out.String()
}

// Reading never panics, and a fault that is accepted is the same after it is written and read again.
func FuzzReadFault(f *testing.F) {
	for _, name := range []string{example, "testdata/faults/quiet.yaml"} {
		text, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text []byte) {
		if bytes.Contains(text, []byte("binary")) {
			t.Skip("!!binary can hold bytes that are not text")
		}
		// A file is only accepted under the name of its id.
		for _, name := range []string{"02.yaml", "quiet.yaml"} {
			fault, err := ReadFault(write(t, name, string(text)))
			if err != nil {
				continue
			}
			written := writeFault(fault)
			again, err := ReadFault(write(t, name, written))
			if err != nil {
				t.Fatalf("accepted, but not after writing it out: %v\n%s", err, written)
			}
			if got := writeFault(again); got != written {
				t.Errorf("wrote\n%s\nthen\n%s", written, got)
			}
		}
	})
}
