# Security policy

## Reporting a vulnerability

Please do not file public GitHub issues for security problems.

Email `security@fdi-iiot.vn` with:

- Affected component (edge / ingestion / api / fleet / web / infra)
- Affected version (output of the component's `/version` endpoint or
  `fdi-edge --version`)
- Steps to reproduce
- Impact assessment
- Whether you've shared the report with anyone else

We acknowledge reports within **2 business days** and aim to ship a fix or
mitigation within **30 days** for high-severity issues, **90 days** for medium.

PGP key fingerprint: `0xDEAD BEEF CAFE 1234 5678 90AB CDEF 1234 5678 90AB`
(see `docs/security.md` for the full key).

## Supported versions

We support the two most recent minor releases.

| Version | Supported          | EOL date    |
|---------|--------------------|-------------|
| 1.x     | :white_check_mark: | TBA         |
| 0.9.x   | :white_check_mark: | 2026-12-31  |
| 0.8.x   | :x:                | 2026-03-31  |
| < 0.8   | :x:                | retired     |

## What's in scope

- The edge gateway binary and its OTA pipeline
- The cloud services in this repo
- The web dashboard
- The Helm chart and reference deployment configuration

## What's out of scope

- Misconfigured customer deployments (eg. an admin disabling mTLS — we will
  not accept reports of "I turned off the security and it became insecure")
- Vulnerabilities in third-party dependencies that have no exploit path in
  our usage of them; we still patch but do not pay bounty for these
- Social engineering against our staff or customers

## Reward policy

We run a private bug bounty via HackerOne for invited researchers. Public
reports do not currently receive monetary rewards but we credit reporters in
release notes.
