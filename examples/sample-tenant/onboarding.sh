#!/usr/bin/env bash
# End-to-end example: onboard a fresh tenant + gateway against the local stack.
# Assumes `make dev-up` is running.
set -euo pipefail

API=http://localhost:8081
FLEET=http://localhost:8082

echo "==> Creating gateway via fleet API"
resp=$(curl -fsS -X POST "$FLEET/v1/gateways" \
  -H 'Content-Type: application/json' \
  -d '{
    "tenant_id":  "demo",
    "gateway_id": "gw-demo-bn-line02",
    "site":       "bacninh-plant1",
    "line":       "assembly-line-02"
  }')

echo "$resp" | jq '{gateway_id, tenant_id, serial, not_after}'

cert=$(echo "$resp" | jq -r .cert_pem)
key=$(echo  "$resp" | jq -r .key_pem)

out=./out/gw-demo-bn-line02
mkdir -p "$out"
echo "$cert" > "$out/client.pem"
echo "$key"  > "$out/client.key"
chmod 600 "$out/client.key"

echo "==> Cert written to $out/"
echo "==> Heartbeat from gateway:"
curl -fsS -X POST "$FLEET/v1/gateways/gw-demo-bn-line02/heartbeat" \
  -H 'Content-Type: application/json' \
  -d '{"buffer_depth": 12}'

echo ""
echo "==> Done. Configure the edge gateway with these certs and point at MQTT broker tcp://localhost:8883."
