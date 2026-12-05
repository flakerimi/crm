#!/usr/bin/env bash
# Every contact of a workspace, page by page (docs/api-v1.md, Lists).
# Reads CRM_URL, CRM_TOKEN (a user token or an integration credential) and,
# for a user token, CRM_WORKSPACE; prints one line per contact, its id and
# names. Needs curl alone.
set -euo pipefail
: "${CRM_URL:?set CRM_URL, such as http://localhost:8080}" "${CRM_TOKEN:?set CRM_TOKEN}"
headers=(-H "Authorization: Bearer $CRM_TOKEN")
[ -n "${CRM_WORKSPACE:-}" ] && headers+=(-H "X-Workspace: $CRM_WORKSPACE")

page=1
per_page=${PER_PAGE:-50}
while :; do
  body=$(curl -sf "${headers[@]}" "$CRM_URL/api/v1/contacts?page=$page&per_page=$per_page&sort=id")
  total=$(printf '%s' "$body" | sed -n 's/.*"total":\([0-9]*\).*/\1/p')
  # One contact a line: id, first and last name.
  printf '%s' "$body" | grep -o '{"id":[0-9]*,[^{}]*"first_name":"[^"]*","last_name":"[^"]*"' |
    sed 's/{"id":\([0-9]*\),.*"first_name":"\([^"]*\)","last_name":"\([^"]*\)"/\1 \2 \3/'
  [ $((page * per_page)) -ge "$total" ] && break
  page=$((page + 1))
done
