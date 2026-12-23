package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"
)

// outcome is what became of a mutant.
type outcome int

const (
	killed outcome = iota + 1
	survived
	notCompiled
)

var (
	// The last line of a test run that failed, also by a panic or the time limit.
	testFailed = regexp.MustCompile(`(?m)^FAIL\t\S+\t[0-9.]+s$`)
	codeError  = regexp.MustCompile(`\.go:\d+:\d+: `)
)

// try runs the tests of the package with the mutant in place of its file.
// go test -overlay does that without touching the repository.
func try(root string, m mutant, limit time.Duration) (outcome, error) {
	dir, err := os.MkdirTemp("", "mutant")
	if err != nil {
		return 0, fmt.Errorf("make a directory for %s: %w", m, err)
	}
	defer os.RemoveAll(dir)
	changed, overlay := filepath.Join(dir, m.file), filepath.Join(dir, "overlay.json")
	// A map of strings cannot fail to be written.
	replace, _ := json.Marshal(map[string]any{"Replace": map[string]string{filepath.Join(root, m.pkg, m.file): changed}})
	for path, content := range map[string][]byte{changed: m.source, overlay: replace} {
		if err := os.WriteFile(path, content, 0o600); err != nil {
			return 0, fmt.Errorf("write %s: %w", m, err)
		}
	}
	output, err := goTest(root, m.pkg, limit, "-overlay="+overlay)
	result, err := judge(output, err)
	if err != nil {
		return 0, fmt.Errorf("try %s: %w", m, err)
	}
	return result, nil
}

// goTest runs the tests of one package. Without vet, so that only a test can
// catch a mutant.
func goTest(root, pkg string, limit time.Duration, flags ...string) ([]byte, error) {
	args := append([]string{"test", "-vet=off", "-count=1", "-failfast", "-timeout=" + limit.String()}, flags...)
	command := exec.Command("go", append(args, "./"+pkg)...)
	command.Dir = root
	return command.CombinedOutput()
}

// judge reads what go test said. A full disk or a broken toolchain also make it
// fail, and must not pass for a killed mutant.
func judge(output []byte, err error) (outcome, error) {
	switch {
	case err == nil:
		return survived, nil
	case testFailed.Match(output):
		return killed, nil
	case bytes.Contains(output, []byte("[build failed]")) && codeError.Match(output):
		return notCompiled, nil
	}
	return 0, fmt.Errorf("go test gave neither a test result nor a compile error: %w\n%s", err, output)
}
