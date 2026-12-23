package spec

import "testing"

func TestParseSelectorRefuses(t *testing.T) {
	for _, text := range []string{
		``, `{}`, `{job=""}`, `{job!="x"}`, `{job=~".*"}`, `{pod=~".+"}`, `{job=~"x"}`,
		`up{job="x"}`, `{__name__="up"}`, `{"up", job="x"}`, `{__name__=~"u.*", job="x"}`,
		`{job="x"} or up`, `{job="x"} offset 5m`, `{job=~"(", pod="x"}`,
	} {
		if s, err := ParseSelector(text); err == nil {
			t.Errorf("ParseSelector(%q) accepted %+v", text, s)
		}
	}
}

func TestSelectorMatches(t *testing.T) {
	tests := []struct {
		selector string
		labels   map[string]string
		want     bool
	}{
		{`{job="a"}`, map[string]string{"job": "a", "pod": "p"}, true},
		{`{job="a"}`, map[string]string{"job": "ab"}, false},
		{`{job="a", pod="p"}`, map[string]string{"job": "a", "pod": "q"}, false},
		// A pattern must fit the whole value.
		{`{ns="s", pod=~"report-.*"}`, map[string]string{"ns": "s", "pod": "report-1"}, true},
		{`{ns="s", pod=~"report-.*"}`, map[string]string{"ns": "s", "pod": "old-report-1"}, false},
		{`{ns="s", pod=~"report"}`, map[string]string{"ns": "s", "pod": "report-1"}, false},
		// A missing label is the empty value.
		{`{job="a", pod=""}`, map[string]string{"job": "a"}, true},
		{`{job="a", pod!=""}`, map[string]string{"job": "a"}, false},
		{`{job="a", pod!~"x.*"}`, map[string]string{"job": "a"}, true},
	}
	for _, test := range tests {
		s, err := ParseSelector(test.selector)
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Matches(test.labels); got != test.want || s.Text != test.selector {
			t.Errorf("%s matches %v = %v, want %v", s.Text, test.labels, got, test.want)
		}
	}
	// A Selector that was not parsed has no matchers. It must not match everything.
	if (Selector{Text: `{job="a"}`}).Matches(map[string]string{"job": "a"}) {
		t.Error("a selector that was never parsed matched")
	}
}
