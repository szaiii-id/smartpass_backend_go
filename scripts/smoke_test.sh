#!/usr/bin/env bash
set -euo pipefail

BASE_URL="${BASE_URL:-http://127.0.0.1:8000}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROOF="$SCRIPT_DIR/sample-proof.png"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

PASS=0
FAIL=0

pass() { PASS=$((PASS + 1)); printf '  \033[32mPASS\033[0m %s\n' "$1"; }
fail() { FAIL=$((FAIL + 1)); printf '  \033[31mFAIL\033[0m %s\n' "$1"; }

assert_eq() {
  if [[ "$1" == "$2" ]]; then pass "$3"; else fail "$3 (expected $2, got $1)"; fi
}

assert_jq() {
  if jq -e "$1" "$2" >/dev/null 2>&1; then pass "$3"; else fail "$3"; fi
}

assert_jq_with_code() {
  local code="$1" filter="$2" file="$3" label="$4"
  if jq -e --arg code "$code" "$filter" "$file" >/dev/null 2>&1; then
    pass "$label"
  else
    fail "$label"
  fi
}

json_status() {
  local method="$1" path="$2" token="$3" body="${4:-}"
  local args=(-sS -o "$TMP/body.json" -w '%{http_code}' -X "$method" "$BASE_URL$path" -H 'Accept: application/json')
  if [[ -n "$token" ]]; then args+=(-H "Authorization: Bearer $token"); fi
  if [[ -n "$body" ]]; then args+=(-H 'Content-Type: application/json' -d "$body"); fi
  curl "${args[@]}"
}

[[ -f "$PROOF" ]] || { echo "sample-proof.png tidak ditemukan"; exit 1; }
command -v jq >/dev/null || { echo "jq wajib terpasang"; exit 1; }

echo "SmartPass smoke test → $BASE_URL"

status=$(json_status GET /healthz "" "")
assert_eq "$status" "200" "healthz"

status=$(json_status POST /api/v1/login "" '{"email":"customer@smartpass.id","password":"password123"}')
assert_eq "$status" "200" "login customer"
assert_jq '.token | length > 20' "$TMP/body.json" "login mengembalikan token"
assert_jq '.user.role == "customer"' "$TMP/body.json" "role customer"
TOKEN=$(jq -r '.token' "$TMP/body.json")

status=$(json_status POST /api/v1/login "" '{"email":"customer@smartpass.id","password":"salah"}')
assert_eq "$status" "401" "login password salah"
assert_jq '.message == "Email atau password salah"' "$TMP/body.json" "pesan login gagal"

status=$(json_status GET /api/v1/events "" "")
assert_eq "$status" "401" "events tanpa token"
assert_jq '.message == "Token tidak valid"' "$TMP/body.json" "pesan token tidak valid"

status=$(json_status GET /api/v1/events "$TOKEN" "")
assert_eq "$status" "200" "events dengan token"
assert_jq '.data | length == 8' "$TMP/body.json" "8 event seeder"
assert_jq '.data[0].event_date | test("^[0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}:[0-9]{2}$")' "$TMP/body.json" "format event_date"

status=$(json_status GET "/api/v1/events?search=Kuliner" "$TOKEN" "")
assert_eq "$status" "200" "events search"
assert_jq '.data | length == 1' "$TMP/body.json" "hasil search"

status=$(json_status GET /api/v1/events "$TOKEN" "")
QUOTA_BEFORE=$(jq '.data[] | select(.id == 7) | .quota_remaining' "$TMP/body.json")

status=$(json_status POST /api/v1/orders "$TOKEN" '{"event_id":7,"quantity":2}')
assert_eq "$status" "201" "buat order"
assert_jq '.data.status == "pending"' "$TMP/body.json" "status order pending"
assert_jq '.data.total_amount == 700000' "$TMP/body.json" "total amount"
ORDER_ID=$(jq -r '.data.order_id' "$TMP/body.json")

status=$(json_status GET /api/v1/events "$TOKEN" "")
QUOTA_HELD=$(jq '.data[] | select(.id == 7) | .quota_remaining' "$TMP/body.json")
assert_eq "$QUOTA_HELD" "$((QUOTA_BEFORE - 2))" "kuota turun saat order dibuat"

status=$(curl -sS -o "$TMP/body.json" -w '%{http_code}' -X POST "$BASE_URL/api/v1/orders/$ORDER_ID/pay" \
  -H "Authorization: Bearer $TOKEN" -F "proof=@$PROOF;type=image/png")
assert_eq "$status" "422" "upload dengan nama field salah"

status=$(curl -sS -o "$TMP/body.json" -w '%{http_code}' -X POST "$BASE_URL/api/v1/orders/$ORDER_ID/pay" \
  -H "Authorization: Bearer $TOKEN" -F "payment_proof=@$PROOF;type=image/png")
assert_eq "$status" "200" "upload bukti bayar"
assert_jq '.data.status == "paid"' "$TMP/body.json" "order menjadi paid"
assert_jq '.data.tickets | length == 2' "$TMP/body.json" "2 tiket diterbitkan"
assert_jq '.data.tickets[0].ticket_code | test("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")' "$TMP/body.json" "ticket_code UUID v4"
TICKET_CODE=$(jq -r '.data.tickets[0].ticket_code' "$TMP/body.json")

status=$(json_status GET /api/v1/events "$TOKEN" "")
QUOTA_AFTER_PAY=$(jq '.data[] | select(.id == 7) | .quota_remaining' "$TMP/body.json")
assert_eq "$QUOTA_AFTER_PAY" "$QUOTA_HELD" "pembayaran tidak mengurangi kuota lagi"

status=$(curl -sS -o "$TMP/body.json" -w '%{http_code}' -X POST "$BASE_URL/api/v1/orders/$ORDER_ID/pay" \
  -H "Authorization: Bearer $TOKEN" -F "payment_proof=@$PROOF;type=image/png")
assert_eq "$status" "422" "pembayaran ganda ditolak"

status=$(json_status GET /api/v1/my-tickets "$TOKEN" "")
assert_eq "$status" "200" "my-tickets"
assert_jq_with_code "$TICKET_CODE" '.data[] | select(.ticket_code == $code) | .used_at == null' "$TMP/body.json" "used_at null untuk tiket baru"
assert_jq_with_code "$TICKET_CODE" '.data[] | select(.ticket_code == $code) | .event.title != ""' "$TMP/body.json" "nested event"

status=$(json_status POST /api/v1/tickets/validate "$TOKEN" "{\"ticket_code\":\"$TICKET_CODE\"}")
assert_eq "$status" "403" "customer tidak boleh validate"

status=$(json_status POST /api/v1/login "" '{"email":"officer@smartpass.id","password":"password123"}')
assert_eq "$status" "200" "login officer"
OFFICER_TOKEN=$(jq -r '.token' "$TMP/body.json")

status=$(json_status POST /api/v1/tickets/validate "$OFFICER_TOKEN" "{\"ticket_code\":\"$TICKET_CODE\"}")
assert_eq "$status" "200" "scan pertama valid"
assert_jq '.valid == true' "$TMP/body.json" "payload valid true"
assert_jq '.checked_in_at | test("^[0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}:[0-9]{2}$")' "$TMP/body.json" "format checked_in_at"

status=$(json_status POST /api/v1/tickets/validate "$OFFICER_TOKEN" "{\"ticket_code\":\"$TICKET_CODE\"}")
assert_eq "$status" "422" "scan kedua ditolak"
assert_jq '.valid == false and .message == "Tiket sudah digunakan"' "$TMP/body.json" "pesan tiket sudah digunakan"

status=$(json_status POST /api/v1/login "" '{"email":"customer@smartpass.id","password":"password123"}')
TOKEN_A=$(jq -r '.token' "$TMP/body.json")
status=$(json_status POST /api/v1/login "" '{"email":"customer@smartpass.id","password":"password123"}')
TOKEN_B=$(jq -r '.token' "$TMP/body.json")
status=$(json_status POST /api/v1/logout "$TOKEN_A" "")
assert_eq "$status" "200" "logout token A"
status=$(json_status GET /api/v1/events "$TOKEN_A" "")
assert_eq "$status" "401" "token A sudah dicabut"
status=$(json_status GET /api/v1/events "$TOKEN_B" "")
assert_eq "$status" "200" "token B tetap valid"

printf '\n%d passed, %d failed\n' "$PASS" "$FAIL"
[[ "$FAIL" -eq 0 ]]
