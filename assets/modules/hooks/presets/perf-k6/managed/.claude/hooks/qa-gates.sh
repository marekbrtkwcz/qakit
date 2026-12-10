#!/usr/bin/env bash
# qakit Stop hook (perf-k6 preset): typecheck and the smoke profile must pass
# before Claude finishes. QAKIT_HOOK_GATES=0 disables this gate temporarily.
set -u
if [ "${QAKIT_HOOK_GATES:-1}" = "0" ]; then
  echo "qakit gates skipped (QAKIT_HOOK_GATES=0)" >&2
  exit 0
fi
cd "${CLAUDE_PROJECT_DIR:-.}" || exit 0
fail() { echo "qakit gates FAILED: $1" >&2; exit 2; }
npm run typecheck || fail "npm run typecheck"
npm run smoke || fail "npm run smoke (k6 smoke profile)"
echo "qakit gates passed (perf-k6)" >&2
exit 0
