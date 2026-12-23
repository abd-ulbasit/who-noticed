package replay

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/prometheus/common/model"
	"github.com/prometheus/prometheus/model/rulefmt"
	"github.com/prometheus/prometheus/promql/parser"
	"github.com/prometheus/prometheus/rules"
	"go.yaml.in/yaml/v3"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// Set is a rule set as read from its folder.
type Set struct {
	SHA256 string // over one line "sha256  file name" for each file
	Files  []string
	Rules  []result.SetRule // recording rules too

	groups []setGroup
	alerts []result.Rule // the alert rules, before any evaluation
}

type setGroup struct {
	file string
	rulefmt.RuleGroup
}

// ruleID names a rule by its place, because alert names repeat.
func ruleID(file, group string, index int) string {
	return fmt.Sprintf("%s/%s/%d", file, group, index)
}

// ReadSet reads every *.yaml file in dir, in the order of their names.
func ReadSet(dir string) (Set, error) {
	var set Set
	var sums strings.Builder
	entries, err := os.ReadDir(dir) // sorted by name
	if err != nil {
		return Set{}, fmt.Errorf("read rule set: %w", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		// A rule file that is skipped would look like a silent rule set.
		if filepath.Ext(name) == ".yml" {
			return Set{}, fmt.Errorf("read rule set %s: %s would be skipped, only *.yaml files are read", dir, name)
		}
		if filepath.Ext(name) != ".yaml" {
			continue
		}
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err == nil {
			err = set.add(name, content)
		}
		if err != nil {
			return Set{}, fmt.Errorf("read rule file %s: %w", filepath.Join(dir, name), err)
		}
		set.Files = append(set.Files, name)
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(content), name)
	}
	if len(set.Files) == 0 {
		return Set{}, fmt.Errorf("read rule set %s: no *.yaml file", dir)
	}
	if len(set.Rules) == 0 {
		return Set{}, fmt.Errorf("read rule set %s: no rules", dir)
	}
	set.SHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte(sums.String())))
	return set, nil
}

// add takes the groups of one file, as Prometheus reads it.
func (set *Set) add(file string, content []byte) error {
	groups, errs := rulefmt.Parse(content, false, model.UTF8Validation, parser.NewParser(parser.Options{}), noLog)
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	// Prometheus reads the first document of a file and only warns about more.
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	var first, second any
	_ = decoder.Decode(&first) // it parsed above
	if err := decoder.Decode(&second); err != io.EOF && (err != nil || second != nil) {
		return errors.New("a second YAML document, which would be skipped")
	}
	for _, g := range groups.Groups {
		set.groups = append(set.groups, setGroup{file, g})
		for i, r := range g.Rules {
			id := ruleID(file, g.Name, i)
			set.Rules = append(set.Rules, result.SetRule{ID: id, Expr: r.Expr, Record: r.Record})
			if r.Record != "" {
				continue
			}
			set.alerts = append(set.alerts, result.Rule{
				ID: id, Alert: r.Alert, Expr: r.Expr, ForSeconds: time.Duration(r.For).Seconds(),
				Severity:       rules.FromMaps(g.Labels, r.Labels).Get("severity"),
				CannotBeJudged: []result.Reason{}, Notes: []string{},
			})
		}
	}
	return nil
}
