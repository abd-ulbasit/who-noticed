package recording

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
)

// Rules is rules.json: the rules that Prometheus ran live.
type Rules struct {
	Groups []Group `json:"groups"`
}

// Group is rules that Prometheus evaluates together. File and name decide at
// which moments.
type Group struct {
	File     string  `json:"file"`
	Name     string  `json:"name"`
	Interval float64 `json:"interval"` // seconds
	Limit    int     `json:"limit"`    // of alerts or series that one rule may give, 0: none
	Rules    []Rule  `json:"rules"`
}

// Rule is one rule of a group.
type Rule struct {
	Kind          string            `json:"type"` // alerting or recording
	Name          string            `json:"name"`
	Query         string            `json:"query"`
	Duration      float64           `json:"duration"`      // seconds before an alert fires
	KeepFiringFor float64           `json:"keepFiringFor"` // seconds it fires on after its expression stops
	Labels        map[string]string `json:"labels"`
}

// ReadRules reads a whole reply of /api/v1/rules. The replay hides what these
// rules wrote, so it refuses a reply in which a rule would be missed.
func ReadRules(r io.Reader) (Rules, error) {
	var rules Rules
	err := readReply(r, &rules)
	if err == nil {
		err = rules.check()
	}
	if err != nil {
		return Rules{}, fmt.Errorf("read the reply about rules: %w", err)
	}
	return rules, nil
}

func (rules Rules) check() error {
	if len(rules.Groups) == 0 {
		return errors.New("no rule groups")
	}
	for _, group := range rules.Groups {
		if group.File == "" || group.Name == "" {
			return fmt.Errorf("group %q of file %q: no file or no name", group.Name, group.File)
		}
		// An empty list is fine. Without one, rules may be there that we miss.
		if group.Rules == nil {
			return fmt.Errorf("group %q: no list of rules", group.Name)
		}
		for i, rule := range group.Rules {
			if rule.Name == "" || rule.Query == "" {
				return fmt.Errorf("group %q, rule %d: no name or no query", group.Name, i)
			}
			if rule.Kind != "alerting" && rule.Kind != "recording" {
				return fmt.Errorf("group %q, rule %q: type %q", group.Name, rule.Name, rule.Kind)
			}
		}
	}
	return nil
}

// ReadMetadataNames reads a whole reply of /api/v1/metadata and gives the names
// of the metrics in it, sorted.
func ReadMetadataNames(r io.Reader) ([]string, error) {
	var metrics map[string]json.RawMessage
	err := readReply(r, &metrics)
	if err == nil && len(metrics) == 0 {
		err = errors.New("no metric names")
	}
	if err != nil {
		return nil, fmt.Errorf("read the reply about metadata: %w", err)
	}
	return slices.Sorted(maps.Keys(metrics)), nil
}

// readReply reads the "data" of a reply of the Prometheus API into data. Fields
// that we do not have are fine here: the reply has many, and may get more.
func readReply(r io.Reader, data any) error {
	text, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	var reply struct {
		Status string          `json:"status"`
		Data   json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(text, &reply); err != nil {
		return err
	}
	if reply.Status != "success" {
		return fmt.Errorf("status %q, want success", reply.Status)
	}
	return json.Unmarshal(reply.Data, data)
}
