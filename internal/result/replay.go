// Package result is what replaying and scoring give, as plain data and as JSON
// files. It exists so that the replay, the scorer and the table can pass results
// to each other through files. If it were wrong, a value could be lost or changed
// on the way, and a verdict would be made from something that was never measured.
package result

import (
	"encoding/json"
	"time"
)

// Replay is what one rule set did over one recording.
type Replay struct {
	Format            int       `json:"format"`
	Recording         string    `json:"recording"`
	ManifestSHA256    string    `json:"manifest_sha256"`
	Set               Set       `json:"set"`
	RanLive           bool      `json:"ran_live"`
	PrometheusLibrary string    `json:"prometheus_library"`
	From              time.Time `json:"from"` // first sample of the recording
	To                time.Time `json:"to"`   // last sample of the recording
	Rules             []Rule    `json:"rules"`
	Alerts            []Alert   `json:"alerts"`
	Load              Load      `json:"load"`
	// Agreement is nil unless this rule set also ran live.
	Agreement *Agreement `json:"agreement,omitempty"`
}

// MarshalJSON writes the two times as Time does.
func (r Replay) MarshalJSON() ([]byte, error) {
	type fields Replay // without this method, so that it does not call itself
	return json.Marshal(struct {
		fields
		From Time `json:"from"`
		To   Time `json:"to"`
	}{fields(r), Time(r.From), Time(r.To)})
}

// Set names a rule set and the version of its files.
type Set struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

// Rule is one alert rule and how its replay went.
type Rule struct {
	ID             string   `json:"id"`
	Alert          string   `json:"alert"`
	Expr           string   `json:"expr"`
	Severity       string   `json:"severity"`
	ForSeconds     float64  `json:"for_seconds"`
	Evaluations    int      `json:"evaluations"`
	Failures       int      `json:"failures"`
	LastError      string   `json:"last_error"`
	CannotBeJudged []Reason `json:"cannot_be_judged"`
	Notes          []string `json:"notes"`
}

// SetRule is a rule as written in the set, alert or recording. It is not in any
// file: replay gives it to the check of what can be judged.
type SetRule struct {
	ID     string
	Expr   string
	Record string // empty for an alert
}

// Reason is a kind, which code acts on, and a text for people.
type Reason struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// Alert is one rule and label set, with every change of its state.
type Alert struct {
	Rule    string            `json:"rule"` // empty for a live alert
	Labels  map[string]string `json:"labels"`
	Changes []Change          `json:"changes"`
}

// Change says that an alert went to a state: pending, firing or inactive.
type Change struct {
	At    time.Time `json:"at"`
	State string    `json:"state"`
}

// MarshalJSON writes the time as Time does.
func (c Change) MarshalJSON() ([]byte, error) {
	type fields Change
	return json.Marshal(struct {
		fields
		At Time `json:"at"`
	}{fields(c), Time(c.At)})
}

// Load is how busy the machine was during the run.
type Load struct {
	MissedEvaluations    float64 `json:"missed_evaluations"`
	SelfScrapeGapSeconds float64 `json:"self_scrape_gap_seconds"`
	CPUWaiting5m         float64 `json:"cpu_waiting_5m"`
	EtcdCommit5mSeconds  float64 `json:"etcd_commit_5m_seconds"`
	// Missing has the JSON names of the numbers above that had no data.
	Missing []string `json:"missing"`
}

// Agreement is how the live alerts and the replayed ones compare.
type Agreement struct {
	Compared           int          `json:"compared"` // pairs of firings
	Same               bool         `json:"same"`
	Differences        []Difference `json:"differences"`
	LargestSeconds     float64      `json:"largest_seconds"`
	PendingDifferences int          `json:"pending_differences"`
}

// Difference is one thing that live and replay do not share.
type Difference struct {
	Labels map[string]string `json:"labels"`
	Text   string            `json:"text"`
}
