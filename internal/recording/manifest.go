// Package recording handles a recording: it packs and unpacks the archive,
// checks its files against the manifest, reads the manifest and the replies of
// Prometheus, and sums up the test bed. It exists so that the judges work from
// checked data. If it were wrong, a run could be judged on files that were
// changed or lost, or on times, checks or rules that the recording does not
// have, and a quiet run of another test bed could be counted.
package recording

import (
	"fmt"
	"io"
	"time"

	"github.com/abd-ulbasit/who-noticed/internal/result"
)

// Manifest is manifest.json: what was run, on what, when, and what the checks said.
type Manifest struct {
	Format           int        `json:"format"`
	ID               string     `json:"id"`
	Trial            bool       `json:"trial"`
	Fault            FaultRef   `json:"fault"`
	InjectionSkipped bool       `json:"injection_skipped"`
	BedSHA256        string     `json:"bed_sha256"`
	Commit           string     `json:"commit"`
	CommitClean      bool       `json:"commit_clean"`
	Versions         Versions   `json:"versions"`
	Machine          Machine    `json:"machine"`
	Settings         Settings   `json:"settings"`
	Times            Times      `json:"times"`
	Checks           []CheckRun `json:"checks"`
	StoppedEarly     string     `json:"stopped_early"` // why, or empty
	// PrometheusFailures are the questions that Prometheus did not answer.
	PrometheusFailures []Failure `json:"prometheus_failures"`
	Files              []File    `json:"files"`
}

// FaultRef names the fault that was run and the version of its action.
type FaultRef struct {
	ID           string `json:"id"`
	ActionSHA256 string `json:"action_sha256"`
}

// Versions of what made up the test bed and the recorder.
type Versions struct {
	Kubernetes string `json:"kubernetes"`
	Kind       string `json:"kind"`
	Chart      string `json:"chart"`
	Prometheus string `json:"prometheus"`
	Go         string `json:"go"`
}

// Machine is what the run ran on.
type Machine struct {
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	CPUs      int    `json:"cpus"`
	MemoryMiB int    `json:"memory_mib"`
	Run       string `json:"run"` // link to the job that ran it
}

// Settings are the times that the run was made with.
type Settings struct {
	WarmupSeconds             int `json:"warmup_seconds"`
	WindowSeconds             int `json:"window_seconds"`
	EvaluationIntervalSeconds int `json:"evaluation_interval_seconds"`
	ScrapeIntervalSeconds     int `json:"scrape_interval_seconds"`
	LookBackDeltaSeconds      int `json:"look_back_delta_seconds"`
}

// Times are the moments of a run, by the clock of Prometheus.
type Times struct {
	Healthy     time.Time `json:"healthy"`
	InjectStart time.Time `json:"inject_start"`
	InjectEnd   time.Time `json:"inject_end"`
	WindowEnd   time.Time `json:"window_end,omitzero"` // zero if the run stopped early
	Snapshot    time.Time `json:"snapshot"`
}

// MarshalJSON writes the times as result.Time does.
func (t Times) MarshalJSON() ([]byte, error) {
	return result.Marshal(struct {
		Healthy     result.Time `json:"healthy"`
		InjectStart result.Time `json:"inject_start"`
		InjectEnd   result.Time `json:"inject_end"`
		WindowEnd   result.Time `json:"window_end,omitzero"`
		Snapshot    result.Time `json:"snapshot"`
	}{
		result.Time(t.Healthy), result.Time(t.InjectStart), result.Time(t.InjectEnd),
		result.Time(t.WindowEnd), result.Time(t.Snapshot),
	})
}

// CheckRun is one run of one check.
type CheckRun struct {
	Moment      string    `json:"moment"` // before, after or end
	Fault       string    `json:"fault"`  // whose check it is
	CheckSHA256 string    `json:"check_sha256"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	Answer      string    `json:"answer"` // works, broken or unclear
	Output      string    `json:"output"`
}

// MarshalJSON writes the times as result.Time does.
func (c CheckRun) MarshalJSON() ([]byte, error) {
	type fields CheckRun // without this method, so that it does not call itself
	return result.Marshal(struct {
		fields
		Start result.Time `json:"start"`
		End   result.Time `json:"end"`
	}{fields(c), result.Time(c.Start), result.Time(c.End)})
}

// Failure is one question that Prometheus did not answer.
type Failure struct {
	Time  time.Time `json:"time"` // by the machine's clock: Prometheus was silent
	Error string    `json:"error"`
}

// MarshalJSON writes the time as result.Time does.
func (f Failure) MarshalJSON() ([]byte, error) {
	type fields Failure
	return result.Marshal(struct {
		fields
		Time result.Time `json:"time"`
	}{fields(f), result.Time(f.Time)})
}

// File is one file of the recording, with what it must hold.
type File struct {
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// ReadManifest reads a manifest, as strictly as result.ReadStrict does. It does
// not say whether the run may be scored: an odd format or time is read as it is.
func ReadManifest(r io.Reader) (Manifest, error) {
	var manifest Manifest
	if err := result.ReadStrict(r, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("read manifest: %w", err)
	}
	return manifest, nil
}
