#!/usr/bin/env bash
# The record workflow runs this before anything slow. It fails when a release is asked for that the
# workflow would skip, so that such a run does not end green with index lines that point nowhere.
# Usage: may-publish.sh PUBLISH TRIAL REF, the two inputs of the workflow and its git ref.
set -euo pipefail
publish=${1:?usage: may-publish.sh PUBLISH TRIAL REF}
trial=${2:?usage: may-publish.sh PUBLISH TRIAL REF}
ref=${3:?usage: may-publish.sh PUBLISH TRIAL REF}
[[ $publish == true ]] || exit 0
[[ $trial == false && $ref == refs/heads/main ]] ||
  { echo "FAIL: publish needs trial off and the branch main; got trial=$trial on $ref" >&2; exit 1; }
