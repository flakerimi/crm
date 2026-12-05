#!/usr/bin/env bash
# The phone's sign-in (docs/api-v1.md, Signing in): a session for one call,
# a user token from it, the session ended, and the token's first list.
# Reads CRM_URL, CRM_EMAIL, CRM_PASSWORD and CRM_WORKSPACE; prints the token
# on its first line, then the first page of contacts. Needs curl alone.
set -euo pipefail
: "${CRM_URL:?set CRM_URL, such as http://localhost:8080}"
: "${CRM_EMAIL:?set CRM_EMAIL}" "${CRM_PASSWORD:?set CRM_PASSWORD}" "${CRM_WORKSPACE:?set CRM_WORKSPACE}"
jar=$(mktemp)
trap 'rm -f "$jar"' EXIT
json() { sed -n "s/.*\"$1\":\"\\([^\"]*\\)\".*/\\1/p"; }
# str is $1 as a JSON string: backslashes, quotes, newlines, returns and
# tabs escaped, so a password is sent as it is typed.
str() {
  local s=${1//\\/\\\\}
  s=${s//\"/\\\"}
  s=${s//$'\n'/\\n}
  s=${s//$'\r'/\\r}
  s=${s//$'\t'/\\t}
  printf '"%s"' "$s"
}

# 1. Sign in: a session cookie in the jar.
curl -sf -c "$jar" -H "Origin: $CRM_URL" -H 'Content-Type: application/json' \
  -d "{\"email\":$(str "$CRM_EMAIL"),\"password\":$(str "$CRM_PASSWORD")}" \
  "$CRM_URL/api/v1/auth/login" >/dev/null

# 2. A token for this device: full, or read for one that only reads.
token=$(curl -sf -b "$jar" -H "Origin: $CRM_URL" -H 'Content-Type: application/json' \
  -d "{\"name\":\"My phone\",\"access\":\"${CRM_ACCESS:-full}\",\"days\":90}" \
  "$CRM_URL/api/v1/tokens" | json secret)

# 3. End the session; the token is what the phone keeps.
curl -sf -b "$jar" -H "Origin: $CRM_URL" -X POST "$CRM_URL/api/v1/auth/logout" >/dev/null
echo "$token"

# The token's first call: a workspace's contacts.
curl -sf -H "Authorization: Bearer $token" -H "X-Workspace: $CRM_WORKSPACE" \
  "$CRM_URL/api/v1/contacts?per_page=20"
echo
