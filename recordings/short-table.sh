#!/usr/bin/env bash
# recordings/short-table.sh TABLE.tsv: the short table for a reader, from the table.tsv that "make table"
# writes. Two lines that head it, with the names of the two rule sets, then one row for each outage: its
# number, its name from specs/faults, and then for stack-defaults and for awesome the verdict, the alert and
# the minutes. It exists so that nobody writes a part of it by hand. If it were wrong, a page would show as
# our result something that the program did not say.
#
# Rows that are not scored, and rows of an older test bed, stay out. An outage that is left with two verdicts
# or two alerts for one rule set needs a person: then there is an error and no table.
# shellcheck disable=SC2016 # in single quotes, $ is read by awk, and ` stands for itself
set -euo pipefail
[[ $# == 1 ]] || { echo "usage: recordings/short-table.sh TABLE.tsv" >&2; exit 2; }
# One line for each fault file, such as "01.yaml:name: scheduler removed".
names=$(cd "$(dirname "$0")/../specs/faults" && grep -H '^name: ' [0-9]*.yaml)

# The names are read first, then the table. The rows are printed at the end, so that an error leaves none.
awk -F'\t' '
  function stop(why) { print "short-table.sh: " why > "/dev/stderr"; failed = 1; exit 1 }
  # one(of, key, value): every recording of the row has to have the same value.
  function one(of, key, value,   part) {
    if (key in of && of[key] != value) {
      split(key, part, SUBSEP)
      stop("outage " part[1] + 0 ": the recordings of " part[2] \
        " have different verdicts or alerts, so this row needs a person")
    }
    of[key] = value
  }
  NR == FNR { split($0, part, ".yaml:name: "); name[part[1]] = part[2]; next }
  # The columns are found by their names.
  FNR == 1 { for (i = 1; i <= NF; i++) at[$i] = i; next }
  FNR == 2 {
    count = split("fault,rule set,verdict,alert,minutes,note", needed, ",")
    for (i = 1; i <= count; i++) if (!(needed[i] in at)) stop("the table has no column \"" needed[i] "\"")
  }
  {
    fault = $at["fault"]
    if (!(fault in seen)) { seen[fault] = 1; faults[++outages] = fault }
  }
  $at["verdict"] == "not scored" || $at["note"] ~ /^another bed(;|$)/ { next }
  {
    key = fault SUBSEP $at["rule set"]
    # A cell lists one value for each recording if they are not all the same.
    count = split($at["verdict"], value, ", ")
    for (i = 1; i <= count; i++) {
      sub(/ \([0-9]+ rules not judged\)/, "", value[i])
      # "*" says that the verdict would change if pending alerts counted. It is not another verdict, and
      # the mark stays.
      plain = value[i]
      marked = sub(/\*/, "", plain)
      one(verdicts, key, plain)
      if (marked || !(key in shown)) shown[key] = value[i]
    }
    count = split($at["alert"], value, ", ")
    for (i = 1; i <= count; i++) one(alerts, key, value[i])
    # The minutes: one number if every recording has it, or else all of them in their order.
    count = split($at["minutes"], value, ", ")
    for (i = 1; i <= count; i++) {
      if (!(key in first)) first[key] = every[key] = value[i]
      else every[key] = every[key] ", " value[i]
      if (value[i] != first[key]) differs[key] = 1
    }
  }
  END {
    if (failed) exit 1
    if (!("fault" in at)) stop("the table has no column \"fault\"")
    if (!outages) stop("the table has no row")
    split("stack-defaults,awesome", sets, ",")
    for (i = 1; i <= outages; i++) {
      fault = faults[i]
      if (!(fault in name)) stop("no name for outage " fault + 0 " in specs/faults")
      row = "| " fault + 0 " | " name[fault]
      for (s = 1; s <= 2; s++) {
        key = fault SUBSEP sets[s]
        if (!(key in verdicts)) stop("outage " fault + 0 " has no scored row for " sets[s])
        alert = alerts[key] == "-" ? "-" : "`" alerts[key] "`"
        row = row " | " shown[key] " | " alert " | " (key in differs ? every[key] : first[key])
      }
      rows = rows row " |\n"
    }
    # The names of the sets, in the order of their columns.
    print "| outage | what broke | kube-prometheus-stack | alert | minutes |" \
      " awesome-prometheus-alerts | alert | minutes |"
    print "|---|---|---|---|---|---|---|---|"
    printf "%s", rows
  }' - "$1" <<<"$names"
