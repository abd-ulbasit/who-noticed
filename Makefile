SHELL := bash
.DEFAULT_GOAL := help
.PHONY: help check lint text facts up facts-live down rulesets

help: ## List the targets
	@grep -E '^[a-z-]+:.*## ' Makefile | sed -E 's/:.*## /\t/' | expand -t 14

check: lint text facts ## Every cheap check, no cluster needed (CI runs this)

lint: ## shellcheck all shell scripts
	@scripts/get-tools.sh shellcheck
	.tools/bin/shellcheck -x $$(git ls-files --cached --others --exclude-standard "*.sh")

text: ## No em dashes, home paths, email addresses or tokens
	scripts/check-text.sh

facts: ## Count the rules in the pinned chart and compare with bed/facts.txt
	bed/facts.sh

check: rulesets
rulesets: ## Get both rule sets and check their checksums and rule counts
	rulesets/test.sh

up: ## Create the test bed cluster and wait until healthy
	bed/up.sh

facts-live: ## Same counts from the running Prometheus
	bed/facts.sh live

down: ## Delete the test bed cluster
	bed/down.sh
