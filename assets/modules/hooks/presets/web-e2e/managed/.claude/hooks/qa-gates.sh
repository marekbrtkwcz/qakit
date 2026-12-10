#!/usr/bin/env bash
# qakit Stop hook (web-e2e preset): typecheck and Playwright tests must pass
# before Claude finishes. QAKIT_HOOK_GATES=0 disables this gate temporarily.
set -u
if [ "${QAKIT_HOOK_GATES:-1}" = "0" ]; then
  echo "qakit gates skipped (QAKIT_HOOK_GATES=0)" >&2
  exit 0
fi
cd "${CLAUDE_PROJECT_DIR:-.}" || exit 0
fail() { echo "qakit gates FAILED: $1" >&2; exit 2; }
npm run typecheck || fail "npm run typecheck"
npx playwright test || fail "npx playwright test"
echo "qakit gates passed (web-e2e)" >&2
exit 0
