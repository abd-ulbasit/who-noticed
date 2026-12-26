SHELL := bash
.DEFAULT_GOAL := help
.PHONY: help check lint text affected healthy facts rulesets blindspot rules recordings closing fmt vet test fuzz mutate up facts-live down record

help: ## List the targets
	@grep -E '^[a-z-]+:.*## ' Makefile | sed -E 's/:.*## /\t/' | expand -t 14

# The checks of "make check", in parts. CI runs the parts side by side (scripts/parts.sh),
# so a check is in a part or it is not in "check" at all.
PART_scripts := lint text affected healthy facts rulesets blindspot rules recordings
PART_closing := closing
PART_go := fmt vet test fuzz
PART_mutate := mutate

check: $(PART_scripts) $(PART_closing) $(PART_go) $(PART_mutate) ## Every cheap check, no cluster needed

lint: ## shellcheck all shell scripts
	@scripts/get-tools.sh shellcheck
	.tools/bin/shellcheck -x $$(git ls-files --cached --others --exclude-standard "*.sh")

text: ## No em dashes, home paths, email addresses or tokens
	scripts/check-text_test.sh
	scripts/check-text.sh

affected: ## Try the rules for what a draft pull request runs, and how CI splits the check
	scripts/affected_test.sh
	scripts/parts_test.sh

healthy: ## Try the health check of the test bed on made-up answers
	bed/healthy_test.sh

facts: ## Compare the pinned chart with bed/facts.txt, and promtool's version with the chart's
	bed/facts.sh
	scripts/facts_test.sh

rulesets: ## Get both rule sets and check their checksums and rule counts
	rulesets/test.sh

blindspot: ## Try the check of the list of BlindSpot's files, then download them and compare
	scripts/blindspot_test.sh
	scripts/blindspot.sh --download

rules: ## Try the check of our own rules on made-up folders, then check the folder rules/
	scripts/check-rules_test.sh
	scripts/check-rules.sh

recordings: ## Try the scripts of the recordings on made-up runs
	recordings/table_test.sh
	recordings/short-table_test.sh
	recordings/score_test.sh
	recordings/compare_test.sh
	recordings/refusals_test.sh
	recordings/missed_test.sh
	recordings/alarms_test.sh
	recordings/new-rules_test.sh
	recordings/new-rules-seam_test.sh
	recordings/runs-seen_test.sh
	recordings/runs-due_test.sh
	recordings/test.sh
	recordings/downloads_test.sh

closing: ## Try the scripts that close the milestones on made-up runs
	scripts/close-milestone-1_test.sh
	scripts/close-milestone-2_test.sh
	scripts/close-milestone-3_test.sh
	scripts/closing-sealed_test.sh
	scripts/close-milestone-4_test.sh
	scripts/closing-seam_test.sh

fmt: ## Fail if gofmt would change a Go file
	@found=$$(gofmt -l $$(git ls-files --cached --others --exclude-standard "*.go")) || exit 1; \
		[[ -z $$found ]] || { echo "FAIL: not formatted with gofmt:" $$found >&2; exit 1; }

vet: ## go vet
	go vet ./...

test: ## Go tests with the race detector, and 85% coverage in each package but main
	@scripts/get-tools.sh jq # a test of the recorder runs its script of facts with this jq
	scripts/coverage.sh

fuzz: ## Every fuzz target for 5 seconds
	scripts/fuzz_test.sh
	scripts/fuzz.sh

# The packages that decide a verdict. Add a new one here and in scripts/affected_test.sh.
DECIDING := internal/proof internal/judgeable internal/agree internal/score internal/repeat internal/blindspot

# CI tries the mutants in two halves, side by side: MUTATE_PART=1/2 and 2/2. Without it, all.
MUTATE_PART := 1/1

mutate: ## Change one thing at a time in the deciding packages: a test must fail
	go run ./scripts/mutate -part $(MUTATE_PART) $(DECIDING)

up: ## Create the test bed cluster and wait until healthy
	bed/up.sh

facts-live: ## Same counts from the running Prometheus
	bed/facts.sh live

record: ## One run on a fresh cluster, then delete it: make record FAULT=02 (or quiet)
	@test -n "$(FAULT)" || { echo "say which: make record FAULT=02" >&2; exit 1; }
	go build -o .tools/bin/noticed ./cmd/noticed
	bed/up.sh
	trap bed/down.sh EXIT; .tools/bin/noticed record -fault specs/faults/$(FAULT).yaml

down: ## Delete the test bed cluster
	bed/down.sh

.PHONY: score
score: ## Score your own rules over the recorded outages: make score RULES=folder FAULTS="02 10"
	@recordings/table.sh score "$(RULES)" "$(FAULTS)"

.PHONY: table
table: ## From the released recordings to the table, in .runs/table.md. MILESTONE=2 for one milestone
	@recordings/table.sh "$(MILESTONE)"

.PHONY: compare
compare: ## Whether we agree with BlindSpot, into a file that is not shown. After make table MILESTONE=3
	@recordings/compare.sh
