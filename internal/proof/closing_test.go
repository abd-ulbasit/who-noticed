package proof_test

import (
	"os"
	"strings"
	"testing"

	"github.com/abd-ulbasit/who-noticed/internal/proof"
)

// scripts/close-milestone-1.sh looks for the text of a skipped injection in the
// problems of a run. A text that changes here has to change there too.
func TestTheClosingScriptLooksForTheSkippedInjection(t *testing.T) {
	r := good()
	r.Manifest.InjectionSkipped = true
	found := proof.Problems(r, limits())
	if len(found) != 1 {
		t.Fatalf("problems of a run with only the injection skipped: %q", found)
	}
	script, err := os.ReadFile("../../scripts/close-milestone-1.sh")
	if err != nil {
		t.Fatal(err)
	}
	if want := `any(. == "` + found[0] + `")`; !strings.Contains(string(script), want) {
		t.Errorf("the closing script does not look for %s", want)
	}
}
