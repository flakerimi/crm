#!/usr/bin/env bash
# Checks a delivery (docs/webhooks.md, Signatures): a timestamp of whole
# seconds within 5 minutes, the signature computed over the timestamp and the
# body as received and compared with hmac.compare_digest, and the id of the
# verified body, parsed as JSON, the same as Webhook-Id. Reads
# WEBHOOK_SECRET, WEBHOOK_ID, WEBHOOK_TIMESTAMP and WEBHOOK_SIGNATURE (the
# three headers) and the body from standard input, unchanged. Prints
# "ok <the body's id>" and exits 0, or says what is wrong and exits 1.
# Needs python3 (its standard library alone).
set -euo pipefail
: "${WEBHOOK_SECRET:?set WEBHOOK_SECRET}" "${WEBHOOK_ID:?set WEBHOOK_ID}"
: "${WEBHOOK_TIMESTAMP?set WEBHOOK_TIMESTAMP}" "${WEBHOOK_SIGNATURE:?set WEBHOOK_SIGNATURE}"
exec python3 -I -c '
import hashlib, hmac, json, os, re, sys, time

def refuse(why):
    print(why, file=sys.stderr)
    sys.exit(1)

body = sys.stdin.buffer.read()
ts = os.environ["WEBHOOK_TIMESTAMP"]
if not re.fullmatch(r"[0-9]{1,12}", ts, flags=re.ASCII):
    refuse("bad timestamp: not whole seconds")
age = int(time.time()) - int(ts, 10)
if abs(age) > 300:
    refuse(f"too old: sent {age}s ago")

mac = hmac.new(os.environ["WEBHOOK_SECRET"].encode(), ts.encode() + b"." + body, hashlib.sha256)
want = "v1=" + mac.hexdigest()
if not hmac.compare_digest(want.encode(), os.environ["WEBHOOK_SIGNATURE"].encode()):
    refuse("bad signature")

try:
    event = json.loads(body)
except ValueError:
    refuse("the body is not JSON")
eid = event.get("id") if isinstance(event, dict) else None
if not isinstance(eid, str) or eid != os.environ["WEBHOOK_ID"]:
    refuse("Webhook-Id is not the body'"'"'s id")
print("ok " + eid)
'
