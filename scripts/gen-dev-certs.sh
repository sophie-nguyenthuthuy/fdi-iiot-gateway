#!/usr/bin/env bash
# Generate development certificates for the local docker-compose stack.
# DO NOT USE IN PRODUCTION.
set -euo pipefail

CERT_DIR="$(cd "$(dirname "$0")/../deploy/compose/emqx/certs" && pwd)"
cd "$CERT_DIR"

mkpair() {
  local cn="$1" out="$2" extra="${3-}"
  openssl req -new -newkey rsa:4096 -days 365 -nodes \
    -keyout "${out}.key" -out "${out}.csr" \
    -subj "/C=VN/ST=BacNinh/L=BacNinh/O=FDI IIoT Dev/CN=${cn}" >/dev/null 2>&1
  openssl x509 -req -in "${out}.csr" -CA ca.pem -CAkey ca.key \
    -CAcreateserial -days 365 -out "${out}.pem" \
    ${extra:+-extfile <(echo "$extra")} >/dev/null 2>&1
  rm -f "${out}.csr"
  echo "  $(basename "${out}.pem")"
}

echo "Generating dev CA (5-year validity)..."
openssl req -x509 -newkey rsa:4096 -days 1825 -nodes \
  -keyout ca.key -out ca.pem \
  -subj "/C=VN/ST=BacNinh/L=BacNinh/O=FDI IIoT Dev/CN=fdi-iiot-dev-ca" >/dev/null 2>&1
echo "  ca.pem"

echo "Generating server cert (emqx)..."
mkpair "emqx" "server" "subjectAltName=DNS:emqx,DNS:localhost,IP:127.0.0.1"

echo "Generating sample gateway cert (gw-acme-bn-line01)..."
mkpair "gw-acme-bn-line01" "gateway"

echo "Generating service cert (svc-ingestion)..."
mkpair "svc-ingestion" "svc"

rm -f ca.srl
chmod 600 *.key
echo ""
echo "Done. Certs written to $CERT_DIR"
echo "WARNING: these are for local development only."
