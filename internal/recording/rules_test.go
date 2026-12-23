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

const reply = `{"status":"success","data":{"groups":[{"file":"f","name":"g","rules":[{"type":"recording","name":"r","query":"up"}]}]}}`

func TestReadRulesRefuses(t *testing.T) {
	if _, err := readRules(reply); err != nil {
		t.Fatalf("the reply that the cases change is refused: %v", err)
	}
	change := func(old, new string) string { return strings.Replace(reply, old, new, 1) }
	tests := []struct{ name, text, want string }{
		{"the query failed", change("success", "error"), `status "error"`},
		{"no data", `{"status":"success"}`, "JSON"},
		{"no groups", `{"status":"success","data":{}}`, "no rule groups"},
		{"no file", change(`"file":"f",`, ""), "no file or no name"},
		{"no group name", change(`"name":"g",`, ""), "no file or no name"},
		{"no rule name", change(`"name":"r",`, ""), "no name or no query"},
		{"no query", change(`,"query":"up"`, ""), "no name or no query"},
		{"no kind", change(`"type":"recording",`, ""), `type ""`},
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
