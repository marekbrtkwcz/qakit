#!/usr/bin/env bash
# qakit Stop hook (go-api preset): go vet and go test must pass before Claude
# finishes. QAKIT_HOOK_GATES=0 disables this gate temporarily.
set -u
if [ "${QAKIT_HOOK_GATES:-1}" = "0" ]; then
  echo "qakit gates skipped (QAKIT_HOOK_GATES=0)" >&2
  exit 0
fi
cd "${CLAUDE_PROJECT_DIR:-.}" || exit 0
fail() { echo "qakit gates FAILED: $1" >&2; exit 2; }
go vet ./... || fail "go vet ./..."
go test ./... || fail "go test ./..."
echo "qakit gates passed (go-api)" >&2
exit 0
