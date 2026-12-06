#!/usr/bin/env bash
# Checks a delivery (docs/webhooks.md, Signatures): the signature over the
# timestamp and the body as received, and a timestamp within 5 minutes.
# Reads WEBHOOK_SECRET, WEBHOOK_ID, WEBHOOK_TIMESTAMP and WEBHOOK_SIGNATURE
# (the three headers) and the body from standard input, unchanged. Prints
# "ok <id>" and exits 0, or says what is wrong and exits 1. Needs openssl.
set -euo pipefail
: "${WEBHOOK_SECRET:?set WEBHOOK_SECRET}" "${WEBHOOK_ID:?set WEBHOOK_ID}"
: "${WEBHOOK_TIMESTAMP:?set WEBHOOK_TIMESTAMP}" "${WEBHOOK_SIGNATURE:?set WEBHOOK_SIGNATURE}"
body=$(mktemp)
trap 'rm -f "$body"' EXIT
cat >"$body"

now=$(date +%s)
age=$((now - WEBHOOK_TIMESTAMP))
if [ "${age#-}" -gt 300 ]; then
  echo "too old: sent ${age}s ago" >&2
  exit 1
fi

want="v1=$( { printf '%s.' "$WEBHOOK_TIMESTAMP"; cat "$body"; } |
  openssl dgst -sha256 -hmac "$WEBHOOK_SECRET" -r | cut -d' ' -f1)"
# Compare digests of both, so the comparison takes the same time however
# much of the signature is right.
a=$(printf '%s' "$want" | openssl dgst -sha256 -r)
b=$(printf '%s' "$WEBHOOK_SIGNATURE" | openssl dgst -sha256 -r)
if [ "$a" != "$b" ]; then
  echo "bad signature" >&2
  exit 1
fi
echo "ok $WEBHOOK_ID"
