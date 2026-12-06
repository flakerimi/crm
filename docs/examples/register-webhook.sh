#!/usr/bin/env bash
# A webhook for the deals' changes (docs/webhooks.md): an administrator signs
# in, makes the webhook, and signs out. Reads CRM_URL, CRM_EMAIL,
# CRM_PASSWORD, CRM_WORKSPACE and WEBHOOK_URL (an https:// address); prints
# the webhook's id, then its secret, which no other answer gives.
# Needs curl alone.
set -euo pipefail
: "${CRM_URL:?set CRM_URL, such as http://localhost:8080}"
: "${CRM_EMAIL:?set CRM_EMAIL}" "${CRM_PASSWORD:?set CRM_PASSWORD}" "${CRM_WORKSPACE:?set CRM_WORKSPACE}"
: "${WEBHOOK_URL:?set WEBHOOK_URL, such as https://example.com/crm}"
jar=$(mktemp)
trap 'rm -f "$jar"' EXIT
# str is $1 as a JSON string: backslashes, quotes, newlines, returns and
# tabs escaped.
str() {
  local s=${1//\\/\\\\}
  s=${s//\"/\\\"}
  s=${s//$'\n'/\\n}
  s=${s//$'\r'/\\r}
  s=${s//$'\t'/\\t}
  printf '"%s"' "$s"
}

curl -sf -c "$jar" -H "Origin: $CRM_URL" -H 'Content-Type: application/json' \
  -d "{\"email\":$(str "$CRM_EMAIL"),\"password\":$(str "$CRM_PASSWORD")}" \
  "$CRM_URL/api/v1/auth/login" >/dev/null

made=$(curl -sf -b "$jar" -H "Origin: $CRM_URL" -H 'Content-Type: application/json' \
  -d "{\"url\":$(str "$WEBHOOK_URL"),\"resources\":[\"deals\"],\"actions\":[\"created\",\"updated\",\"deleted\"]}" \
  "$CRM_URL/api/v1/workspaces/$CRM_WORKSPACE/webhooks")

curl -sf -b "$jar" -H "Origin: $CRM_URL" -X POST "$CRM_URL/api/v1/auth/logout" >/dev/null
sed -n 's/^{"id":\([0-9]*\),.*/\1/p' <<<"$made"
sed -n 's/.*"secret":"\([^"]*\)".*/\1/p' <<<"$made"
