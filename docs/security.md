# Security

This is the security design + threat model. Read alongside
[architecture.md](architecture.md).

## Trust boundaries

```
  ┌──── factory floor ────┐      ┌──── public internet ────┐      ┌── our cloud ──┐
  │                       │      │                         │      │                │
  │   PLCs   ─[OT VLAN]─  │      │   MQTT 8883 (mTLS)      │      │   EMQX → svc   │
  │       \               │      │   HTTPS 443 (TLS)       │      │   API → DB     │
  │        Edge Gateway   │ ───> │                         │ ───> │   Fleet → CA   │
  │         (only         │      │                         │      │                │
  │          outbound)    │      │                         │      │                │
  └───────────────────────┘      └─────────────────────────┘      └────────────────┘
```

We control **factory floor** and **our cloud**. We do not control the
public internet, and we do not assume the factory IT team is competent —
the gateway must defend itself even on a hostile LAN.

## Authentication

| Subject              | Authentication mechanism                            |
|----------------------|-----------------------------------------------------|
| Edge gateway → MQTT  | X.509 client cert, signed by `fdi-iiot-mqtt-ca`     |
| Backend svc → MQTT   | X.509 client cert, CN=`svc-<name>`                  |
| Backend svc → DB     | Postgres password from SecretsManager / KMS         |
| User → web           | OIDC (Keycloak) Authorization Code + PKCE           |
| Web → API            | Bearer JWT (ID token), audience `fdi-api`           |
| NOC → fleet API      | mTLS via the operator VPN                           |

There is no shared "API key" in this product. Every interaction is
authenticated to a specific identity that can be revoked individually.

## Cryptography

- **TLS** — minimum TLS 1.2 everywhere; TLS 1.3 preferred. Server cert
  chains from public ICAs (Let's Encrypt) for browser-facing endpoints.
  Internal MQTT uses a private CA we operate; rotated annually.
- **Client certs** — ECDSA P-256, 365-day validity, no wildcard CNs.
- **JWT** — RS256 signed by Keycloak; we validate signature + audience +
  expiry on every request.
- **At rest** — TimescaleDB on EBS with KMS-encrypted volumes; backups
  encrypted with a separate KMS key.

## Threat model (STRIDE summary)

Detailed table in
[docs/runbooks/threat-model.md](runbooks/threat-model.md). Summary of the
ones we lose sleep over:

| Threat                                  | Likelihood | Impact     | Mitigation                          |
|-----------------------------------------|------------|------------|-------------------------------------|
| Stolen factory PC → exfil cert          | Medium     | High       | Cert is per-gateway; revoke on report; topic ACL limits blast radius to one tenant |
| Malicious OTA pushed by compromised CI  | Low        | Critical   | OTA signed by offline release key; gateway verifies signature before install |
| Insider on NOC reads customer data      | Low        | High       | All NOC queries logged to immutable audit; quarterly access review |
| MITM on factory uplink                  | Medium     | Medium     | mTLS prevents content tampering; cert pinning to our CA prevents downgrade |
| SQL injection in API                    | Low        | High       | All queries are parameterized; RLS provides defense-in-depth |
| XSS / CSRF in web                       | Low        | Medium     | CSP, sameSite cookies, framework escapes |

## OTA pipeline

1. Release branch builds → cosign-signed artifacts
2. Signed manifest published to `https://artifacts.fdi-iiot.vn/manifests/<channel>/manifest.json`
3. Gateway polls every 6h
4. Gateway verifies signature with bundled public key, downloads, verifies
   sha256, atomically swaps the systemd unit, reboots if needed
5. New version posts a "post-upgrade" health beacon; if missing within 10
   min, the bootloader rolls back

The release private key lives offline on a YubiKey held by the security
lead. CI signs candidate artifacts but production-channel signing is a
manual step gated on QA sign-off.

## Secrets management

- Production: AWS Secrets Manager / GCP Secret Manager → External Secrets
  Operator → Kubernetes Secrets. No secrets in git.
- Dev: docker-compose has hard-coded dev passwords. They are clearly
  marked and only work against the local stack.
- The repo runs gitleaks in CI; commits with secret-like strings are
  blocked.

## Vietnam-specific compliance

See [docs/data-residency-vn.md](data-residency-vn.md) for Decree 53/2022.

For Decree 13/2023 (personal data): operator/shift-leader identities are
treated as personal data. We store them in the `users` table with the
minimum fields required (email, display name, role). DPO contact:
`dpo@fdi-iiot.vn`.
