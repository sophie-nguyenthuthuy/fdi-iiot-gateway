# Local dev certificates

These are **DEVELOPMENT ONLY** certificates for the local docker-compose stack.
They are checked in to make `make dev-up` work out of the box. They MUST NOT
be used outside of local development.

To regenerate:

```bash
../../scripts/gen-dev-certs.sh
```

The script produces:

- `ca.pem`, `ca.key`           — dev root CA (5-year validity)
- `server.pem`, `server.key`    — EMQX server cert (CN=emqx)
- `gateway.pem`, `gateway.key`  — sample gateway client cert
                                  (CN=gw-acme-bn-line01)
- `svc.pem`, `svc.key`          — backend service client cert (CN=svc-ingestion)

The fleet service uses `ca.pem`+`ca.key` to mint per-gateway client certs when
provisioning. In production, the CA private key never leaves the HSM-backed
KMS; the fleet service signs via a remote signer.
