package recording

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func readRules(text string) (Rules, error) { return ReadRules(strings.NewReader(text)) }

func readNames(text string) ([]string, error) { return ReadMetadataNames(strings.NewReader(text)) }

// testdata/rules.json is a real reply of /api/v1/rules, cut down to two rules.
// It has many fields that we do not read.
func TestReadRules(t *testing.T) {
	rules, err := readRules(example(t, "rules.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rules.Groups) != 2 {
		t.Fatalf("%d groups, want 2", len(rules.Groups))
	}
	group := rules.Groups[0]
	if group.Name != "alertmanager.rules" || group.Interval != 30 || !strings.HasPrefix(group.File, "/etc/prometheus/rules/") {
		t.Errorf("group %q, every %v s, file %q", group.Name, group.Interval, group.File)
	}
	rule := group.Rules[0]
	if rule.Kind != "alerting" || rule.Name != "AlertmanagerFailedReload" || rule.Duration != 600 ||
		rule.Labels["severity"] != "critical" || !strings.HasSuffix(rule.Query, "== 0") {
		t.Errorf("alert rule read as %+v", rule)
	}
	if kind := rules.Groups[1].Rules[0].Kind; kind != "recording" {
		t.Errorf("kind %q, want recording", kind)
	}
}

func TestReadRulesKeepFiringFor(t *testing.T) {
	rules, err := readRules(strings.Replace(reply, `"query":"up3"`, `"query":"up3","keepFiringFor":90`, 1))
	if err != nil || rules.Groups[1].Rules[1].KeepFiringFor != 90 {
		t.Errorf("rules %+v, error %v, want keepFiringFor 90", rules, err)
	}
}

func TestReadRulesLimit(t *testing.T) {
	rules, err := readRules(strings.Replace(reply, `"name":"g2",`, `"name":"g2","limit":3,`, 1))
	if err != nil || rules.Groups[1].Limit != 3 {
		t.Errorf("rules %+v, error %v, want limit 3", rules, err)
	}
}

// Two groups with two rules each. The cases break the last one, so that a check
// which stops early shows.
const reply = `{"status":"success","data":{"groups":[` +
	`{"file":"f","name":"g","rules":[{"type":"recording","name":"r","query":"up"},{"type":"alerting","name":"a","query":"up"}]},` +
	`{"file":"f2","name":"g2","rules":[{"type":"recording","name":"r2","query":"up2"},{"type":"alerting","name":"b","query":"up3"}]}]}}`

func TestReadRulesRefuses(t *testing.T) {
	if _, err := readRules(reply); err != nil {
		t.Fatalf("the reply that the cases change is refused: %v", err)
	}
	// change changes the last place that has old.
	change := func(old, new string) string {
		at := strings.LastIndex(reply, old)
		return reply[:at] + new + reply[at+len(old):]
	}
	const list = `,"rules":[{"type":"recording","name":"r2","query":"up2"},{"type":"alerting","name":"b","query":"up3"}]`
	tests := []struct{ name, text, want string }{
		{"the query failed", change("success", "error"), `status "error"`},
		{"no data", `{"status":"success"}`, "JSON"},
		{"no groups", `{"status":"success","data":{}}`, "no rule groups"},
		{"no file", change(`"file":"f2",`, ""), "no file or no name"},
		{"no group name", change(`"name":"g2",`, ""), "no file or no name"},
		{"no list of rules", change(list, ""), "no list of rules"},
		{"null for the list of rules", change(list, `,"rules":null`), "no list of rules"},
		{"list of rules misspelt", change(`"rules"`, `"rulez"`), "no list of rules"},
		{"no rule name", change(`"name":"b",`, ""), "no name or no query"},
		{"no query", change(`,"query":"up3"`, ""), "no name or no query"},
		{"no kind", change(`"type":"alerting",`, ""), `type ""`},
		{"another kind", change(`"alerting"`, `"other"`), `type "other"`},
		{"text after it", reply + "{}", "after top-level value"},
		{"not JSON", "no", "invalid character"},
	}
	for _, test := range tests {
		_, err := readRules(test.text)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: error %v, want one with %q", test.name, err, test.want)
		}
	}
}

// A rule file may have a group without rules. Its list is empty, not missing.
func TestReadRulesTakesAGroupWithAnEmptyList(t *testing.T) {
	_, err := readRules(`{"status":"success","data":{"groups":[{"file":"f","name":"g","rules":[]}]}}`)
	if err != nil {
		t.Error(err)
	}
}

// testdata/metadata.json is a real reply of /api/v1/metadata, cut down to three metrics.
func TestReadMetadataNames(t *testing.T) {
	names, err := readNames(example(t, "metadata.json"))
	want := []string{"aggregator_discovery_aggregation_count_total", "alertmanager_alerts", "alertmanager_alerts_invalid_total"}
	if err != nil || !slices.Equal(names, want) {
		t.Errorf("names %q, error %v, want %q", names, err, want)
	}
}

func TestReadMetadataNamesRefuses(t *testing.T) {
	tests := []struct{ name, text, want string }{
		{"the query failed", `{"status":"error","data":{"up":[]}}`, `status "error"`},
		{"no metric", `{"status":"success","data":{}}`, "no metric names"},
		{"a list", `{"status":"success","data":["up"]}`, "cannot unmarshal array"},
		{"cut off", `{"status":"success","data":{"up":[]`, "unexpected end"},
	}
	for _, test := range tests {
		_, err := readNames(test.text)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: error %v, want one with %q", test.name, err, test.want)
		}
	}
}

// asReply puts data back into the form the reader takes.
func asReply(t *testing.T, data any) string {
	text, err := json.Marshal(map[string]any{"status": "success", "data": data})
	if err != nil {
		t.Fatalf("accepted but not written: %v", err)
	}
	return string(text)
}

func FuzzReadRules(f *testing.F) {
	f.Add(example(f, "rules.json"))
	f.Add(reply)
	f.Fuzz(func(t *testing.T, text string) {
		rules, err := readRules(text)
		if err != nil {
			return
		}
		again, err := readRules(asReply(t, rules))
		if err != nil || !reflect.DeepEqual(again, rules) {
			t.Fatalf("read as %+v, then as %+v, error %v", rules, again, err)
		}
	})
}

func FuzzReadMetadataNames(f *testing.F) {
	f.Add(example(f, "metadata.json"))
	f.Fuzz(func(t *testing.T, text string) {
		names, err := readNames(text)
		if err != nil {
			return
		}
		data := map[string]any{}
		for _, name := range names {
			data[name] = []any{}
		}
		again, err := readNames(asReply(t, data))
		if err != nil || !slices.Equal(again, names) {
			t.Fatalf("read as %q, then as %q, error %v", names, again, err)
		}
	})
}
