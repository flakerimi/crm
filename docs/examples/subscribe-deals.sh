#!/usr/bin/env bash
# The deals' changes in a workspace as they happen (docs/api-v1.md, Live
# changes). Reads CRM_URL, CRM_TOKEN and CRM_WORKSPACE (an integration
# credential may leave it out); prints "ready" on each connect, when the
# deals should be read again since the stream does not replay, and one
# line per change of a deal: the action and the deal's id. It reconnects
# when the stream drops; stop it with Ctrl-C. Needs curl alone. Durable,
# signed deliveries are row crm-webhooks's, which adds its example here.
set -uo pipefail
: "${CRM_URL:?set CRM_URL, such as http://localhost:8080}" "${CRM_TOKEN:?set CRM_TOKEN}"
url="$CRM_URL/api/v1/workspaces/live?workspace=${CRM_WORKSPACE:-}"

while :; do
  curl -sfN -H "Authorization: Bearer $CRM_TOKEN" -H 'Accept: text/event-stream' "$url" |
    while IFS= read -r line; do
      case $line in
        'event: ready') echo ready ;;
        'data: {"workspace_id":'*'"resource":"deals"'*)
          action=$(printf '%s' "$line" | sed 's/.*"action":"\([a-z]*\)".*/\1/')
          id=$(printf '%s' "$line" | sed 's/.*"id":\([0-9]*\).*/\1/')
          echo "$action $id" ;;
      esac
    done
  [ "${ONCE:-}" = 1 ] && exit 0
  sleep 3
done
