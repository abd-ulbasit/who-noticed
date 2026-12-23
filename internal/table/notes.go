package table

import (
	"cmp"
	"strings"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// notes writes, as a list, what there is to say below the table about one row.
func notes(line func(string, ...any), s result.Score) {
	if pendingDiffers(s) {
		line(`- \* would be %s if alerts that were only pending in a quiet run counted as known`,
			s.VerdictIfPendingCounted)
	}
	if s.TargetChanged {
		line("- the target was changed after the recording")
	}
	for _, p := range s.Problems {
		line("- not scored, %s: %s", p.Kind, p.Text)
	}
	if s.Verdict == "unjudged" {
		line(`- "unjudged" means cannot be judged: nothing new fired, but a rule that cannot be judged ` +
			"matched the target or a consequence")
	}
	if alert := unjudgedMatch(s); alert != "" {
		line("- a rule that cannot be judged matched the target or a consequence: %s", alert)
	}
	// None of them is on the target or a consequence, so one name says too little.
	if s.Verdict == "misleading" {
		for _, a := range s.New {
			line("- new alert: %s, severity %s, minutes %s", a.Labels["alertname"], a.Severity, minutes(a.Seconds))
		}
	}
	line("- quiet runs used: %s", cmp.Or(strings.Join(s.QuietUsed, ", "), "none"))
	for _, q := range s.QuietRefused {
		for _, r := range q.Reasons {
			line("- quiet run refused: %s, %s: %s", q.ID, r.Kind, r.Text)
		}
	}
	for _, u := range s.CannotBeJudged {
		var why []string
		for _, r := range u.Why {
			why = append(why, r.Text)
		}
		line("- cannot be judged: %s (rule %s): %s", u.Alert, u.Rule, strings.Join(why, "; "))
	}
}
