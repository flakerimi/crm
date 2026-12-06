#!/usr/bin/env bash
# Checks a delivery (docs/webhooks.md, Signatures): a timestamp of whole
# seconds within 5 minutes, the signature over the timestamp and the body as
# received, compared in constant time, and the body's event id the same as
# Webhook-Id. Reads WEBHOOK_SECRET, WEBHOOK_ID, WEBHOOK_TIMESTAMP and
# WEBHOOK_SIGNATURE (the three headers) and the body from standard input,
# unchanged. Prints "ok <the body's id>" and exits 0, or says what is wrong
# and exits 1. Needs openssl.
set -euo pipefail
: "${WEBHOOK_SECRET:?set WEBHOOK_SECRET}" "${WEBHOOK_ID:?set WEBHOOK_ID}"
: "${WEBHOOK_TIMESTAMP?set WEBHOOK_TIMESTAMP}" "${WEBHOOK_SIGNATURE:?set WEBHOOK_SIGNATURE}"
body=$(mktemp)
trap 'rm -f "$body"' EXIT
cat >"$body"

# The timestamp is 1 to 12 decimal digits, read in base 10, before any sum.
ts=$WEBHOOK_TIMESTAMP
if ! [[ $ts =~ ^[0-9]{1,12}$ ]]; then
  echo "bad timestamp: not whole seconds" >&2
  exit 1
fi
age=$(($(date +%s) - 10#$ts))
if ((age > 300 || age < -300)); then
  echo "too old: sent ${age}s ago" >&2
  exit 1
fi

want="v1=$( { printf '%s.' "$ts"; cat "$body"; } |
  openssl dgst -sha256 -hmac "$WEBHOOK_SECRET" -r | cut -d' ' -f1)"

# equal compares two strings in constant time, as hmac.compare_digest does:
# every character of the expected one is looked at, whatever differs.
equal() {
  local a=$1 b=$2 diff=0 i x y
  ((${#a} == ${#b})) || return 1
  for ((i = 0; i < ${#a}; i++)); do
    printf -v x '%d' "'${a:i:1}"
    printf -v y '%d' "'${b:i:1}"
    diff=$((diff | (x ^ y)))
  done
  ((diff == 0))
}
if ! equal "$want" "$WEBHOOK_SIGNATURE"; then
  echo "bad signature" >&2
  exit 1
fi

# The id is the verified body's, and the header must say the same.
id=$(grep -o '"id":"evt_[A-Z2-7]\{26\}"' "$body" | head -n1 | cut -d'"' -f4)
if [ -z "$id" ] || [ "$id" != "$WEBHOOK_ID" ]; then
  echo "Webhook-Id is not the body's id" >&2
  exit 1
fi
echo "ok $id"
