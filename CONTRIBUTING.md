# Contributing

This is a commercial product. External contributions are accepted but require
a signed CLA. Open an issue first to discuss non-trivial changes.

## Development environment

- Go 1.22+
- Node 20+ (pnpm 9)
- Docker 24+ with buildx
- `golangci-lint`, `migrate` (golang-migrate)

```bash
make dev-up           # full local stack
make edge-test        # tests for the edge gateway
make services-test    # tests for cloud services
make web-test         # tests for the dashboard
make ci               # what CI runs
```

## Branching

- `main` is always releasable.
- Feature branches: `feat/<short-slug>`.
- Bug fixes: `fix/<short-slug>`.
- Hotfix from a release tag: `hotfix/v<x.y.z>-<slug>`.

## Commit messages

Conventional commits:

```
feat(edge): add Modbus RTU support
fix(api): tenant filter on /v1/gateways returned wrong slice
chore(deps): bump emqx to 5.4
```

The CI release pipeline derives the changelog from commit messages, so be
disciplined about the type prefix.

## Code review

- Two approvals for changes to `edge/` (gateway runs in customer factories — we
  can't push a bad release).
- One approval for `services/`, `web/`, and infra changes.
- Security-sensitive changes (auth, mTLS, OTA) require sign-off from the
  security lead — see [docs/security.md](docs/security.md).

## Testing expectations

- Edge gateway: unit tests for every parser/encoder, integration test against
  the OPC-UA simulator in `examples/opcua-simulator`.
- Services: unit tests + a contract test against the real broker (EMQX) and
  database (TimescaleDB) running in Docker.
- Web: component tests with Vitest, smoke e2e with Playwright.

A PR with no tests for new behavior will be rejected.

## CLA

By submitting a contribution you confirm you have the right to license the work
under the Apache 2.0 license and agree to the CLA in `docs/cla.md`.
