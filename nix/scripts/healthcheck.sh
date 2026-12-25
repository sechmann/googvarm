#!/usr/bin/env bash
# Checks the app's /healthz endpoint (app + database). Run every minute by
# googvarm-health.timer. If PING_URL is set (healthchecks.io style), reports
# the result there; the external service alerts you on /fail *or* on silence,
# so a dead server is caught too.
set -uo pipefail

URL="${HEALTH_URL:-http://127.0.0.1:3000/healthz}"

if curl -fsS -m 10 "$URL" > /dev/null; then
  [ -n "${PING_URL:-}" ] && curl -fsS -m 10 --retry 3 "$PING_URL" > /dev/null
  exit 0
fi

echo "health check failed: $URL" >&2
[ -n "${PING_URL:-}" ] && curl -fsS -m 10 --retry 3 "$PING_URL/fail" > /dev/null
exit 1
