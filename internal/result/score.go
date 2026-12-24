package result

// Score is the verdict on one rule set and one outage, with the reasons.
type Score struct {
	Format    int    `json:"format"`
	Recording string `json:"recording"`
	Fault     string `json:"fault"`
	Set       Set    `json:"set"`
	// BedSHA256 is the test bed of the run, as its manifest has it.
	BedSHA256 string `json:"bed_sha256"`
	// The quiet runs given to the scorer: each is in one of the two lists.
	QuietUsed    []string  `json:"quiet_used"`
	QuietRefused []Refused `json:"quiet_refused"`
	Scored       bool      `json:"scored"`
	Problems     []Reason  `json:"problems"` // why the run is not scored
	Verdict      string    `json:"verdict"`  // empty when not scored
	// EarnedBy is the alert that the verdict rests on. Nil for silent.
	EarnedBy                *Earned `json:"earned_by"`
	VerdictIfPendingCounted string  `json:"verdict_if_pending_counted"`
	// UnjudgedMatch is an alert of a rule that cannot be judged, on the target
	// or a consequence.
	UnjudgedMatch      *Earned  `json:"unjudged_match"`
	TargetChanged      bool     `json:"target_changed"`
	AnyCriticalSeconds *float64 `json:"any_critical_seconds"` // nil if none
	Compared           int      `json:"compared"`
	// PendingDifferences is how many alerts that only went pending differ between
	// live and replay. See Agreement.
	PendingDifferences int        `json:"pending_differences"`
	New                []NewAlert `json:"new"`
	LeftOut            []LeftOut  `json:"left_out"`
	CannotBeJudged     []Unjudged `json:"cannot_be_judged"`
	Notes              []string   `json:"notes"`
}

// Refused is a quiet run that the scorer did not use.
type Refused struct {
	ID      string   `json:"id"`
	Reasons []Reason `json:"reasons"`
}

// Earned is the alert behind a verdict. All seconds here are counted from the
// start of the injection.
type Earned struct {
	Alert    string            `json:"alert"`
	Rule     string            `json:"rule"`
	Severity string            `json:"severity"`
	Seconds  float64           `json:"seconds"`
	Labels   map[string]string `json:"labels"`
	Matched  string            `json:"matched"` // the selector that fits, if one does
}

// NewAlert is an alert that the outage brought.
type NewAlert struct {
	Rule              string            `json:"rule"`
	Labels            map[string]string `json:"labels"`
	Seconds           float64           `json:"seconds"`
	Severity          string            `json:"severity"`
	Is                string            `json:"is"` // target, consequence or other
	PendingInQuietRun bool              `json:"pending_in_quiet_run"`
}

// FiredInQuietRun begins the Why of an alert that a quiet run took out. The
// scorer writes it, and the table counts those alerts by it.
const FiredInQuietRun = "fired in quiet run "

// LeftOut is an alert that fired in the window and does not count, and why.
type LeftOut struct {
	Rule    string            `json:"rule"`
	Labels  map[string]string `json:"labels"`
	Seconds float64           `json:"seconds"`
	Why     string            `json:"why"`
}

// Unjudged is a rule that cannot be judged on this recording. Fired says that it
// fired at some time in the recording, also before the window.
type Unjudged struct {
	Rule  string   `json:"rule"`
	Alert string   `json:"alert"`
	Fired bool     `json:"fired"`
	Why   []Reason `json:"why"`
}
