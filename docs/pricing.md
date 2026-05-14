# Pricing (internal reference)

This is internal sales reference; the customer-facing pricing page is
generated separately.

## Tiers

| Tier        | Price / gateway / month | Tag limit | Sample rate | Retention (hot) | Retention (cold) | Support       |
|-------------|-------------------------|-----------|-------------|-----------------|------------------|---------------|
| Standard    | 2 400 000 VND           | 200       | 1 Hz        | 90 d            | 2 y              | Mon-Fri 8-17  |
| Premium     | 4 800 000 VND           | 500       | 5 Hz        | 90 d            | 5 y              | 24×7          |
| Enterprise  | Quote                   | unlimited | 10 Hz       | 365 d           | 7 y              | 24×7 + named SE |

All tiers include:
- The edge gateway hardware (Advantech UNO-2271G or equivalent) on a
  3-year warranty.
- Onboarding visit (1 engineer × 2 days on-site).
- Quarterly OTA firmware updates.
- Customer dashboard for up to 10 users (Standard) / 50 users (Premium).

## Add-ons

| Add-on                                          | Price                    |
|------------------------------------------------|--------------------------|
| Additional user seats                          | 80 000 VND / user / month |
| In-country data replica (Decree 53/2022)       | 6 000 000 VND / month flat |
| Sparkplug B → northbound (Ignition/AVEVA push) | 8 000 000 VND / month / target |
| Custom OEE configuration & training            | 25 000 000 VND one-off   |
| Dedicated SRE on-call rotation                 | 40 000 000 VND / month   |

## Discount guidance

- Customer has 5+ sites: 10% off all gateways.
- Annual prepay: 15% off.
- 3-year prepay: 25% off (plus we lock the price for the term).
- Reference customer (case study + on-site visit rights): up to 30% off.

## What we will NOT discount

- The in-country replica add-on (it's a hard infra cost).
- The hardware itself if customers want < $2 000 VND/mo on Standard
  (we lose money on the BOM at that point).

## Competitive notes

- **Litmus Automation, Crosser, HiveMQ Edge** — feature-comparable but
  priced in USD for the global market. We win on local presence,
  Vietnamese support, and a turnkey hardware bundle.
- **DIY (Node-RED + custom MQTT setup)** — what most factories try first.
  We win when their attempt has been running for 6+ months and is still
  fragile. Common entry point: "we have data flowing but nobody owns it."
- **Siemens MindSphere / Bosch IoT Suite** — enterprise pricing.
  Realistically only top-tier customers consider them; we don't compete
  on the same opportunities.
