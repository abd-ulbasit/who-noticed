package record

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Bed is what the recorder does on the test bed. Local is the real one.
type Bed interface {
	// Healthy gives what is wrong with the bed, nothing if it is healthy.
	Healthy(ctx context.Context) (problems []string, err error)
	// Script runs a script of a fault file or of the recorder and gives what it
	// printed. With strict, it stops at its first failing command. An error
	// means that it did not run. One that was cut off has a status that is not 0.
	Script(ctx context.Context, run string, strict bool, limit time.Duration) (output string, status int, err error)
	// CopySnapshot copies the named snapshot of Prometheus into dir.
	CopySnapshot(ctx context.Context, name, dir string) error
}

// The most output of a script that is kept.
const maxOutput = 4000

// Local is the test bed on this machine. It is used from the root of the
// repository.
type Local struct{}

// Healthy asks bed/healthy.sh: status 0 healthy, 1 one problem per line, 2 it
// could not look.
func (Local) Healthy(ctx context.Context) ([]string, error) {
	output, status, err := bash(ctx, "bed/healthy.sh")
	switch {
	case err != nil:
		return nil, err
	case status == 0:
		return nil, nil
	case status == 1:
		return strings.Split(output, "\n"), nil
	}
	return nil, fmt.Errorf("bed/healthy.sh ended with status %d: %s", status, output)
}

// Script runs run after bed/env.sh.
func (Local) Script(ctx context.Context, run string, strict bool, limit time.Duration) (string, int, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	options := "set -uo pipefail"
	if strict {
		options = "set -euo pipefail"
	}
	return bash(ctx, options+"\nsource bed/env.sh\n"+run)
}

// CopySnapshot copies the snapshot out of the node's folder of the Prometheus
// Pod. The image of Prometheus has no tar, so "kubectl cp" cannot.
func (Local) CopySnapshot(ctx context.Context, name, dir string) error {
	output, status, err := bash(ctx, `set -euo pipefail
source bed/env.sh
from=$(docker exec "$MONITORING_NODE" sh -c 'echo /var/lib/kubelet/pods/*/volumes/kubernetes.io~empty-dir/prometheus-kps-kube-prometheus-stack-prometheus-db/snapshots/$1' sh "$1")
docker cp "$MONITORING_NODE:$from" "$2"`, name, dir)
	if err == nil && status != 0 {
		err = fmt.Errorf("status %d: %s", status, output)
	}
	if err != nil {
		return fmt.Errorf("copy the snapshot %s: %w", name, err)
	}
	return nil
}

// bash runs script with stdin closed. The output is stdout and stderr together.
// When the time of ctx is up, the script is cut off: its status is -1, and a last
// line of the output says so, as the script itself may have printed nothing.
func bash(ctx context.Context, script string, args ...string) (string, int, error) {
	var limit time.Duration
	if deadline, ok := ctx.Deadline(); ok {
		limit = time.Until(deadline).Round(time.Second)
	}
	// Not exec.CommandContext: it stops watching the time when bash ends, while
	// something that bash left behind may still hold the output open. And it
	// gives an error when the time is already up, which would end the run.
	command := exec.Command("bash", append([]string{"-c", script, "bash"}, args...)...)
	var printed bytes.Buffer
	command.Stdout, command.Stderr = &printed, &printed
	// A process group of its own, so that the end of the time also ends what the
	// script started. Otherwise we would wait for that to close the output.
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := command.Start(); err != nil {
		return "", 0, fmt.Errorf("run bash: %w", err)
	}
	stop := context.AfterFunc(ctx, func() { syscall.Kill(-command.Process.Pid, syscall.SIGKILL) })
	err := command.Wait()
	cutOff := !stop()
	var ended *exec.ExitError
	if err != nil && !errors.As(err, &ended) {
		return "", 0, fmt.Errorf("run bash: %w", err)
	}
	output := strings.TrimSpace(printed.String())
	// Cut in the middle of a letter would not survive JSON: the letter goes.
	output = strings.ToValidUTF8(output[:min(len(output), maxOutput)], "")
	if cutOff {
		return strings.TrimSpace(fmt.Sprintf("%s\ncut off after %v", output, limit)), -1, nil
	}
	return output, command.ProcessState.ExitCode(), nil
}

// factsScript prints what the run runs on, as a part of a manifest. The times
// between scrapes and evaluations are asked from the running Prometheus.
const factsScript = `source bed/chart.env
commit=$(git rev-parse HEAD)
changes=$(git status --porcelain)
kubernetes=$(kubectl get node "$CONTROL_PLANE" -o 'jsonpath={.status.nodeInfo.kubeletVersion}')
kind=$(kind version | awk '{print $2}')
docker=$(docker info --format '{"cpus":{{.NCPU}},"bytes":{{.MemTotal}}}')
config=$(prom status/config)
flags=$(prom status/flags)
jq -nc --arg commit "$commit" --arg changes "$changes" --arg kubernetes "$kubernetes" --arg kind "$kind" \
  --arg chart "$CHART_VERSION" --argjson docker "$docker" --argjson config "$config" --argjson flags "$flags" '
  def seconds: [scan("([0-9]+)([hms])") | (.[0] | tonumber) * {h: 3600, m: 60, s: 1}[.[1]]] | add // error("no time");
  def every(name): $config.data.yaml | capture("\\b" + name + ": (?<time>[0-9hms]+)").time | seconds;
  {commit: $commit, commit_clean: ($changes == ""),
   versions: {kubernetes: $kubernetes, kind: $kind, chart: $chart},
   machine: {cpus: $docker.cpus, memory_mib: ($docker.bytes / 1048576 | floor),
     run: (if env.GITHUB_RUN_ID then "\(env.GITHUB_SERVER_URL)/\(env.GITHUB_REPOSITORY)/actions/runs/\(env.GITHUB_RUN_ID)" else "" end)},
   settings: {evaluation_interval_seconds: every("evaluation_interval"), scrape_interval_seconds: every("scrape_interval"),
     look_back_delta_seconds: ($flags.data["query.lookback-delta"] | seconds)}}'`
