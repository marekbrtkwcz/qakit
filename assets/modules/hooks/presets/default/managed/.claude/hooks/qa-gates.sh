#!/usr/bin/env bash
# qakit Stop hook (ai-overlay preset): no code gates are configured for this
# preset, so the hook passes. Attach a domain preset (or add gates here) to
# enforce lint and tests before Claude finishes a response.
set -u
echo "qakit gates: none configured for preset ai-overlay" >&2
exit 0
