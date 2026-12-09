#!/usr/bin/env bash
#
# End-to-end demo against a running API and simulator:
#   make up && make migrate-up && make seed
#   make run                      # terminal 1
#   make sim SIM_SPEED=5          # terminal 2
#   ./scripts/demo.sh             # terminal 3
#
# Requires curl and jq. Every step prints what it is doing.
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
EMAIL="${DEMO_EMAIL:-demo-driver@example.com}"
PASSWORD="${DEMO_PASSWORD:-Passw0rd!}"
NAME="${DEMO_NAME:-Demo Driver}"
TOPUP_PAISE="${TOPUP_PAISE:-100000}"

if ! command -v jq >/dev/null; then
  echo "jq is required (sudo apt install jq)" >&2
  exit 1
fi

say() { printf '\n== %s\n' "$*"; }
fail() { printf 'error: %s\n' "$*" >&2; exit 1; }

post() { # post PATH JSON [extra curl args...]
  local path=$1 body=$2
  shift 2
  curl -sS -X POST "$BASE_URL$path" -H 'Content-Type: application/json' "$@" -d "$body"
}

get() { # get PATH [extra curl args...]
  local path=$1
  shift
  curl -sS "$BASE_URL$path" "$@"
}

say "Waiting for $BASE_URL/ready"
for _ in $(seq 1 30); do
  if curl -sSf "$BASE_URL/ready" >/dev/null 2>&1; then break; fi
  sleep 1
done
curl -sSf "$BASE_URL/ready" >/dev/null || fail "API is not ready at $BASE_URL"
curl -sS "$BASE_URL/ready" | jq -c .

say "Signing in as $EMAIL (creating the account if needed)"
TOKEN=$(post /api/v1/auth/login "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}" | jq -r '.token // empty')
if [[ -z "$TOKEN" ]]; then
  post /api/v1/auth/signup "{\"name\":\"$NAME\",\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}" >/dev/null || true
  TOKEN=$(post /api/v1/auth/login "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}" | jq -r '.token // empty')
fi
[[ -n "$TOKEN" ]] || fail "could not log in"
AUTH=(-H "Authorization: Bearer $TOKEN")
echo "token acquired"

say "Wallet before top-up"
get /api/v1/wallet "${AUTH[@]}" | jq -c .wallet

say "Creating a ₹$(awk "BEGIN{printf \"%.2f\", $TOPUP_PAISE/100}") mock UPI order"
KEY="demo-topup-$(date +%s)-$RANDOM"
ORDER=$(post /api/v1/wallet/topup "{\"amount_paise\":$TOPUP_PAISE}" \
  "${AUTH[@]}" -H "Idempotency-Key: $KEY")
ORDER_ID=$(jq -r '.order.gateway_order_id // empty' <<<"$ORDER")
[[ -n "$ORDER_ID" ]] || fail "top-up failed: $ORDER"
echo "order: $ORDER_ID"

say "Paying the order twice (the second delivery must not credit again)"
post "/api/v1/dev/payments/$ORDER_ID/pay" '{}' | jq -c '.payment.status'
post "/api/v1/dev/payments/$ORDER_ID/pay" '{}' | jq -c '.payment.status'

WALLET=$(get /api/v1/wallet "${AUTH[@]}")
echo "$WALLET" | jq -c .wallet
BALANCE=$(jq -r '.wallet.balance_paise' <<<"$WALLET")
(( BALANCE >= TOPUP_PAISE )) || fail "wallet was not credited: $BALANCE"
(( BALANCE < TOPUP_PAISE * 2 )) || fail "wallet was credited more than once: $BALANCE"

say "Finding an online CCS2 connector"
CONNECTOR_ID=""
STATION_ID=""
for STATION_ID in $(get "/api/v1/stations?lat=28.61&lng=77.21&radius_km=25&connector_type=CCS2&vehicle_class=car&limit=20" \
  | jq -r '.stations[].id'); do
  DETAIL=$(get "/api/v1/stations/$STATION_ID")
  FOUND=$(jq -r '
    .station.chargers[]
    | select(.status == "online")
    | .connectors[]
    | select(.type == "CCS2" and (.status == "available" or .status == "preparing"))
    | .id' <<<"$DETAIL" | head -1)
  if [[ -n "$FOUND" ]]; then
    CONNECTOR_ID=$FOUND
    break
  fi
done
[[ -n "$CONNECTOR_ID" ]] || fail "no free CCS2 connector; is the simulator running?"

say "Starting a session on connector $CONNECTOR_ID"
SESSION_KEY="demo-session-$(date +%s)-$RANDOM"
SESSION=$(post /api/v1/sessions/start "{\"connector_id\":$CONNECTOR_ID}" \
  "${AUTH[@]}" -H "Idempotency-Key: $SESSION_KEY")
SESSION_ID=$(jq -r '.session.id // empty' <<<"$SESSION")
[[ -n "$SESSION_ID" ]] || fail "start failed: $SESSION"
echo "$SESSION" | jq -c '.session | {id, status, hold_amount_paise, connector_id}'

say "Waiting for the charger to confirm (session goes active)"
STATUS=""
for _ in $(seq 1 60); do
  STATUS=$(get "/api/v1/sessions/$SESSION_ID" "${AUTH[@]}" | jq -r '.session.status')
  [[ "$STATUS" == "active" ]] && break
  [[ "$STATUS" == "failed" ]] && fail "session failed: $(get "/api/v1/sessions/$SESSION_ID" "${AUTH[@]}" | jq -c .session.failure_reason)"
  sleep 1
done
[[ "$STATUS" == "active" ]] || fail "session did not become active (last status: $STATUS)"
echo "session is active"

say "Waiting for meter values"
for _ in $(seq 1 60); do
  SESSION_JSON=$(get "/api/v1/sessions/$SESSION_ID" "${AUTH[@]}")
  ENERGY=$(jq -r '.session.energy_wh' <<<"$SESSION_JSON")
  (( ENERGY > 0 )) && break
  sleep 1
done
jq -c '.session | {status, energy_wh, current_cost_paise}' <<<"$SESSION_JSON"

say "Stopping the session"
post "/api/v1/sessions/$SESSION_ID/stop" '{}' "${AUTH[@]}" | jq -c '.session.status'

say "Waiting for the final bill and invoice"
STATUS=""
for _ in $(seq 1 90); do
  STATUS=$(get "/api/v1/sessions/$SESSION_ID" "${AUTH[@]}" | jq -r '.session.status')
  [[ "$STATUS" == "completed" ]] && break
  sleep 1
done
[[ "$STATUS" == "completed" ]] || fail "session did not complete (last status: $STATUS)"

FINAL=$(get "/api/v1/sessions/$SESSION_ID" "${AUTH[@]}")
echo "$FINAL" | jq -c '.session | {status, energy_wh, amount_paise, stop_reason}'

say "Invoice"
INVOICE=$(get "/api/v1/sessions/$SESSION_ID/invoice" "${AUTH[@]}")
echo "$INVOICE" | jq -c '.invoice | {invoice_number, subtotal_paise, tax_paise, total_paise}'
jq -r '.invoice.line_items[] | "  \(.description): \(.amount_paise) paise"' <<<"$INVOICE"

SESSION_AMOUNT=$(jq -r '.session.amount_paise' <<<"$FINAL")
INVOICE_AMOUNT=$(jq -r '.invoice.total_paise' <<<"$INVOICE")
[[ "$SESSION_AMOUNT" == "$INVOICE_AMOUNT" ]] || fail "invoice ($INVOICE_AMOUNT) != session ($SESSION_AMOUNT)"

say "Wallet after charging"
get /api/v1/wallet "${AUTH[@]}" | jq -c .wallet

say "Last ledger entries"
get "/api/v1/wallet/transactions?limit=5" "${AUTH[@]}" \
  | jq -r '.transactions[] | "  \(.entry_type): \(.amount_paise) paise (balance=\(.balance_after_paise), held=\(.held_after_paise))"'

printf '\nDemo complete: top-up, double delivery, charge, stop, invoice and ledger all agree.\n'
