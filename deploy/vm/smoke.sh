#!/usr/bin/env bash
# Smoke test for a deployed InferMesh demo gateway.
#   deploy/vm/smoke.sh https://gw.203-0-113-10.sslip.io https://your-app.vercel.app
# Checks what a browser UI depends on and what must NOT be public. Exits non-zero on any failure.
set -u
BASE="${1:?usage: smoke.sh <gateway-base-url> <ui-origin>}"
ORIGIN="${2:?usage: smoke.sh <gateway-base-url> <ui-origin>}"
BASE="${BASE%/}"
fail=0
check() { # name, ok(0/1), detail
  if [ "$2" = 0 ]; then echo "PASS  $1"; else echo "FAIL  $1  ($3)"; fail=1; fi
}
code() { curl -s -o /dev/null -w '%{http_code}' --max-time 15 "$@"; }
body='{"messages":[{"role":"user","content":"hi"}]}'

r=$(curl -s --max-time 15 "$BASE/readyz"); echo "$r" | grep -q '"ready":true'; check "readyz reports ready" $? "$r"
r=$(curl -s --max-time 15 "$BASE/v1/backends"); echo "$r" | grep -q '"healthy":true'; check "v1/backends lists a healthy backend" $? "$r"
r=$(curl -s --max-time 15 "$BASE/v1/chat/completions" -d "$body"); echo "$r" | grep -q '"completion_tokens"'; check "non-streaming completion returns usage" $? "$r"
r=$(curl -sN --max-time 15 "$BASE/v1/chat/completions" -d '{"stream":true,"messages":[{"role":"user","content":"hi"}]}'); echo "$r" | grep -q '\[DONE\]'; check "SSE stream ends with [DONE]" $? "no [DONE]"
h=$(curl -s -i --max-time 15 -X OPTIONS "$BASE/v1/chat/completions" -H "Origin: $ORIGIN" -H 'Access-Control-Request-Method: POST'); echo "$h" | grep -qi "access-control-allow-origin: $ORIGIN"; check "CORS preflight allows $ORIGIN" $? "$h"
c=$(code -X OPTIONS "$BASE/v1/chat/completions" -H 'Origin: https://not-allowed.example' -H 'Access-Control-Request-Method: POST'); [ "$c" = 403 ]; check "CORS preflight rejects an unknown origin" $? "status $c"
c=$(code "$BASE/metrics"); [ "$c" = 404 ]; check "/metrics is not public" $? "status $c"
c=$(code "$BASE/"); [ "$c" = 404 ]; check "unknown paths return 404" $? "status $c"
exit $fail
