# Runbook: gateway-offline

Triggered when a gateway has not posted a heartbeat in **5 minutes** for
production-tier tenants, or **15 minutes** for standard-tier.

## Decide severity

| Condition                                              | Severity |
|--------------------------------------------------------|----------|
| Single gateway, customer tier=standard                 | P3       |
| Single gateway, customer tier=premium/enterprise       | P2       |
| ≥3 gateways same tenant in <10 min                     | P1       |
| ≥10 gateways across tenants in <10 min                 | P0       |

## P0 / P1 first 5 minutes

1. Check the EMQX dashboard: is the broker up? CPU/mem normal?
2. Check Grafana `IIoT — Fleet Overview` → "Recent disconnects" panel.
3. If broker is unhealthy, escalate to **platform on-call** and follow
   `emqx-cluster-down.md`.
4. If broker is healthy, this is a customer-side problem (multi-tenant
   outages from broker issues hit ≫10 gateways).

## P2 / P3 investigation

1. `kubectl exec` into the fleet pod and grab the last 100 heartbeats:
   ```
   curl -s http://fleet:8082/admin/gateways/<id>/history | jq
   ```
2. Was the last seen value increasing then suddenly stopped, or were
   there gaps before? Steady → suggests power loss at the factory.
   Intermittent gaps → suggests cellular/WAN flakiness.
3. Check the gateway's last health beacon — buffer depth and oldest_age
   tell you whether it was healthy when it stopped.

## Notification

- P0/P1: auto-page via PagerDuty. Notify customer within 15 min over the
  ticket + Zalo group.
- P2: ticket, no page. Customer notified by end-of-day.
- P3: ticket, no notification unless > 2h outage.

## Recovery

- If the customer confirms power was lost and is restored: the gateway
  should reappear within ~2 min of boot. Watch for it.
- If the network is the problem and the customer's IT cannot fix in 4h,
  ship a 4G USB modem (we keep them in the BN warehouse) as a backup
  uplink and walk them through plugging it in.
- If the hardware appears dead, ship a hot-spare PC. Reissue cert with
  the same `gateway_id` (the fleet API accepts re-provisioning of an
  existing id; the old cert is revoked).

## Postmortem

Required for P0/P1, optional for P2. Template in
`docs/runbooks/postmortem-template.md`.
