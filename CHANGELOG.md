# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Initial production-grade scaffold:
  - Go edge gateway with OPC-UA + Modbus polling, BoltDB store-and-forward
    buffer, MQTT 5 + Sparkplug B uplink, mTLS, command channel
  - Cloud services: ingestion (MQTT → TimescaleDB), API (chi + OIDC),
    fleet (provisioning + OTA manifest)
  - Next.js dashboard (Vietnamese UI) with Keycloak auth
  - TimescaleDB hypertables + continuous aggregates + compression
  - Helm chart with NetworkPolicies, ServiceMonitor, PodDisruptionBudget
  - GitHub Actions CI/CD: build, test, govulncheck, trivy, gitleaks,
    multi-arch image release + cosign signing
  - Documentation: architecture, security, data-residency-vn, customer
    onboarding playbook, runbooks
  - OPC-UA simulator for local development
