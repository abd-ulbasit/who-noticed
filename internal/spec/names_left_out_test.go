package spec

import (
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/prometheus/prometheus/model/labels"
)

// The fault files of the six outages of "Rules of our own" in specs/README.md have ids over 18. Their selectors
// may use alertname to take an alert in, never to leave one out: whoever writes such a file knows the names in the
// two sets and not those in ours.

// namesLeftOut gives the selectors of f that leave an alert out by its name, if f is held to that rule. An id
// that is not a number is held to it too.
func namesLeftOut(f Fault) []string {
	if id, err := strconv.Atoi(f.ID); err == nil && id <= 18 {
		return nil
	}
	var found []string
	for _, s := range slices.Concat(f.Target, consequenceSelectors(f)) {
		if slices.ContainsFunc(s.matchers, leavesANameOut) {
			found = append(found, s.Text)
		}
	}
	return found
}

func leavesANameOut(m *labels.Matcher) bool {
	return m.Name == "alertname" && (m.Type == labels.MatchNotEqual || m.Type == labels.MatchNotRegexp)
}

func TestNewFaultFilesLeaveNoNameOut(t *testing.T) {
	for _, f := range faultFiles(t) {
		if found := namesLeftOut(f); found != nil {
			t.Errorf("fault %s leaves alerts out by their name: %q", f.ID, found)
		}
	}
}

// No file of the six is there yet, so the rule is tried on made-up ones.
func TestNamesLeftOut(t *testing.T) {
	for _, test := range []struct {
		id, target, consequence string
		leavesOut               bool
	}{
		{id: "19", target: `{job="x", alertname!="A"}`, leavesOut: true},
		{id: "19", target: `{job="x", alertname!~"A.*"}`, leavesOut: true},
		{id: "24", target: `{job="x", alertname != "A"}`, leavesOut: true},
		{id: "24", target: `{job="x", alertname !~ "A|B"}`, leavesOut: true},
		{id: "19", target: `{job="x"}`, consequence: `{namespace="y", alertname!="A"}`, leavesOut: true},
		{id: "a", target: `{job="x", alertname!="A"}`, leavesOut: true},
		// Taking a name in, and leaving out by another label.
		{id: "19", target: `{alertname="A"}`, consequence: `{namespace="y", alertname=~"A|B"}`},
		{id: "19", target: `{job="x", pod!="a", node!~"b"}`},
		// The 18 were written before this rule, and some of them leave names out.
		{id: "18", target: `{job="x", alertname!="A"}`},
		{id: "05", target: `{job="x", alertname!~"A"}`},
	} {
		text := fmt.Sprintf("format: 1\nid: %q\nname: x\nbreaks: x\ninject: {within: 1m, run: x}\n"+
			"check: {asks: x, within: 1m, run: x, works: a, broken: b}\ntarget: ['%s']\n", test.id, test.target)
		if test.consequence != "" {
			text += fmt.Sprintf("consequences: [{because: x, match: ['%s']}]\n", test.consequence)
		}
		f, err := ReadFault(write(t, test.id+".yaml", text))
		if err != nil {
			t.Fatal(err)
		}
		if found := namesLeftOut(f); (found != nil) != test.leavesOut {
			t.Errorf("id %s, target %s, consequence %q: found %q, want a name left out: %v",
				test.id, test.target, test.consequence, found, test.leavesOut)
		}
	}
}
