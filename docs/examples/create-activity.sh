#!/usr/bin/env bash
# A meeting on a deal, with a follow-up date (docs/api-v1.md, The records).
# Reads CRM_URL, CRM_TOKEN, CRM_WORKSPACE (for a user token), DEAL_ID and
# optionally DUE_AT (RFC 3339); prints the activity made. A field that
# breaks its rule is a 422 naming it, which curl prints and fails on.
set -euo pipefail
: "${CRM_URL:?set CRM_URL, such as http://localhost:8080}" "${CRM_TOKEN:?set CRM_TOKEN}" "${DEAL_ID:?set DEAL_ID}"
headers=(-H "Authorization: Bearer $CRM_TOKEN" -H 'Content-Type: application/json')
[ -n "${CRM_WORKSPACE:-}" ] && headers+=(-H "X-Workspace: $CRM_WORKSPACE")
due=${DUE_AT:-$(date -u -d '+7 days' +%Y-%m-%dT09:00:00Z 2>/dev/null || date -u -v+7d +%Y-%m-%dT09:00:00Z)}

curl -s --fail-with-body "${headers[@]}" \
  -d "{\"kind\":\"meeting\",\"subject\":\"Review the proposal\",\"deal_id\":$DEAL_ID,\"due_at\":\"$due\"}" \
  "$CRM_URL/api/v1/activities"
echo
