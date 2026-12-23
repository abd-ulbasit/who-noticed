package score

import (
	"strings"
	"testing"

	"github.com/abd-ulbasit/who-noticed/internal/recording"
)

// Whatever the index holds, reading it does not panic, and a text with an
// accepted quiet run of this bed that is not here never passes.
func FuzzIndex(f *testing.F) {
	const here = "quiet1\tquiet\tyes\t\t1\ta\tu\tbed-a\n"
	for _, lines := range []string{"", here, here + "quiet9\tquiet\tyes\t\t1\ta\tu\tbed-a\n",
		"run\texample\tyes\t\t1\ta\tu\tbed-a\nquiet9\tquiet\tyes\t\t1\ta\tu\tbed-a",
		"quiet9\tquiet\tno\ttrial\t1\ta\tu\tbed-a\nquiet9\tquiet\tyes\t\t1\ta\tu\tbed-old\n",
		"quiet9\tquiet\tyes\n", "\tquiet\tyes\t\t1\ta\tu\tbed-a\n", "\n\n", "\r\n"} {
		f.Add(indexHeader + "\n" + lines)
	}
	f.Add("")
	quiet := []recording.Recording{{Manifest: recording.Manifest{ID: "quiet1"}}}
	f.Fuzz(func(t *testing.T, index string) {
		id, err := notDownloaded(index, "bed-a", quiet)

		// The same question, asked of the text in another way.
		var missing []string
		for _, line := range strings.Split(index, "\n")[1:] {
			c := strings.Split(line, "\t")
			if len(c) == 8 && c[1] == "quiet" && c[2] == "yes" && c[7] == "bed-a" && c[0] != "quiet1" {
				missing = append(missing, c[0])
			}
		}
		switch {
		case err != nil: // refused, so it did not pass
		case len(missing) == 0 && id != "":
			t.Errorf("%q: asks for %q, which need not be there", index, id)
		// An empty id would read as "nothing is missing".
		case len(missing) > 0 && (id == "" || id != missing[0]):
			t.Errorf("%q: asks for %q, want %q", index, id, missing[0])
		}
	})
}
