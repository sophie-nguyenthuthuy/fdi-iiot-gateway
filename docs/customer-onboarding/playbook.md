# Customer onboarding playbook

For our field engineering team. Walks through what happens from "contract
signed" to "data flowing to the customer dashboard."

Target duration: **2 working days on-site**, 1 day prep.

## Day -7: Pre-engagement

- [ ] Account manager creates the tenant in the operator console
  (`POST /admin/v1/tenants`). Tenant slug must match the customer's
  intended cert CN (lowercase, no spaces).
- [ ] Confirm with customer's IT/OT:
  - Static outbound NAT IP from the factory (we whitelist it on EMQX as
    defense in depth, in addition to mTLS).
  - DNS resolution from the factory for `mqtt.fdi-iiot.vn` and
    `fleet.fdi-iiot.vn`.
  - Firewall rule for outbound TCP/8883.
  - Power + Ethernet at the install location (typically the MES rack).
- [ ] Ship the pre-provisioned industrial PC by Giao Hàng Nhanh / VietPost
  with insurance. Expected 3-5 day transit to BN/BD/HP.

## Day 0: Pre-flight (in our office)

- [ ] Flash Debian 12 + the FDI base image (Ansible playbook
  `ansible/base-flash.yml`).
- [ ] Run `fleet onboard --tenant <slug> --gateway-id gw-<slug>-<site>-<line>`
  on the laptop. This:
  1. Calls the fleet service to mint a client cert.
  2. Writes the cert + key + CA to `/etc/fdi/certs/` on the PC.
  3. Renders `/etc/fdi/gateway.yaml` from the template.
  4. Enables the `fdi-edge` systemd unit (but does not start it).
- [ ] Run the **bench test**: connect the PC to a Prosys OPC-UA simulator
  on the LAN, start the gateway, verify data appears in the customer's
  dashboard.

## Day 1: On-site install

Morning:

1. Confirm with the customer's electrical team that the install location
   is energized and has an Ethernet drop.
2. Mount the PC in the rack (DIN rail or rack shelf depending on space).
3. Connect Ethernet to the OT VLAN.
4. Connect a USB keyboard + portable monitor for diagnostics.
5. Boot the PC. Confirm DHCP succeeded or assign a static IP per the
   customer's plan.
6. Run `fdi-edge --version` and `fdi-edge --config /etc/fdi/gateway.yaml --dry-run`.
   The dry-run validates config and resolves all configured OPC-UA endpoints.

Afternoon:

7. With the customer's PLC engineer present, browse the OPC-UA address
   space of each PLC (`opcua-browser opc.tcp://...`). Identify the tags
   the customer wants on the dashboard. Common ones:
   - **OEE** — running, idle, cycle counter, reject counter
   - **environment** — temperature, humidity, vibration
   - **quality** — per-station pass/fail counters
8. Update `/etc/fdi/gateway.yaml` with the chosen tags. Push back to
   the fleet service so the canonical config lives in the cloud:
   `fleet config push gw-<slug>-<site>-<line> --file /etc/fdi/gateway.yaml`.
9. Start the systemd unit: `systemctl enable --now fdi-edge`.
10. Verify in the dashboard:
   - Gateway status flips to `online` within 30 s.
   - At least one tag from each source is producing data.
   - Buffer depth is < 100 (samples drain in real time).

## Day 2: Knowledge transfer + sign-off

- [ ] Walk the customer through the dashboard in Vietnamese. Cover:
  - Reading the fleet page (status, last seen)
  - Reading telemetry charts
  - Setting an alert threshold
  - Inviting additional users
- [ ] Hand over the **operations sheet** (PDF) with:
  - NOC contact (24×7): `+84 28 7300 xxxx` and `noc@fdi-iiot.vn`
  - Severity definitions and response times
  - What we monitor (and what we don't) — eg. we do NOT monitor PLC
    health beyond reachability
- [ ] Customer signs the install acceptance form.
- [ ] Update the CRM: site moved from `provisioned` to `live`.

## Common gotchas

- **Customer firewall blocks 8883 but allows 443.** Use the WSS variant
  (config: `broker: wss://mqtt.fdi-iiot.vn/mqtt`). Throughput is slightly
  lower but the security properties are identical.
- **PLC requires Basic128Rsa15 security policy.** Edit
  `sources[*].security_policy` accordingly. None of the modern Siemens
  PLCs accept `None` anymore.
- **Mitsubishi MELSEC with no native OPC-UA.** Install a Kepware
  ServerEX as a sidecar — we license a redistribution from Kepware for
  this case.
- **Network is double-NAT'd through a corporate proxy.** Set
  `HTTPS_PROXY=` in `/etc/default/fdi-edge` and confirm the proxy
  whitelists our MQTT host.
