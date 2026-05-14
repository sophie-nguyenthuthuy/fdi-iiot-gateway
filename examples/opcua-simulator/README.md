# OPC-UA simulator (development only)

A small Python server that pretends to be a factory PLC over OPC-UA. The
edge gateway in the dev docker-compose stack polls it so you can validate
the full edge → cloud path without real hardware.

Run standalone:

```bash
docker build -t fdi-opcua-sim .
docker run --rm -p 4840:4840 fdi-opcua-sim
```

It's brought up automatically by `make dev-up` under the `opcua-sim`
service in [deploy/compose/docker-compose.yml](../../deploy/compose/docker-compose.yml).

Nodes exposed (namespace index 2):

| NodeId                              | Type    | Behavior                       |
|-------------------------------------|---------|--------------------------------|
| `ns=2;s=Demo.Static.Scalar.Int32`   | Int32   | Monotonic counter, +1 per tick |
| `ns=2;s=Demo.Dynamic.Scalar.Double` | Double  | Oscillating temperature 55-65  |
| `ns=2;s=Demo.Static.Scalar.Boolean` | Boolean | line_running, flips ~30 s      |

> Not for production use. No security policies are configured.
