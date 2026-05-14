"""
Tiny OPC-UA server that mimics a factory assembly line for local dev.

Exposes (under namespace 2):
  Demo.Static.Scalar.Int32      - monotonically increasing counter
  Demo.Dynamic.Scalar.Double    - oscillating temperature (60 +/- 5 degC)
  Demo.Static.Scalar.Boolean    - line_running flag, flips every ~30s

The edge gateway dev config polls these every 1s.
"""
import asyncio
import math
import os
import random
import time

from asyncua import Server, ua


async def main():
    port = int(os.getenv("SIM_PORT", "4840"))
    hz = float(os.getenv("SIM_UPDATE_HZ", "5"))
    period = 1.0 / hz

    server = Server()
    await server.init()
    server.set_endpoint(f"opc.tcp://0.0.0.0:{port}/freeopcua/server/")
    server.set_server_name("FDI Dev OPC-UA Simulator")
    server.set_security_policy([ua.SecurityPolicyType.NoSecurity])

    ns = await server.register_namespace("urn:fdi:dev-sim")

    folder = await server.nodes.objects.add_folder(ns, "Demo")
    static = await folder.add_folder(ns, "Static")
    dynamic = await folder.add_folder(ns, "Dynamic")
    scalar_s = await static.add_folder(ns, "Scalar")
    scalar_d = await dynamic.add_folder(ns, "Scalar")

    counter = await scalar_s.add_variable(ns, "Int32", 0, ua.VariantType.Int32)
    running = await scalar_s.add_variable(ns, "Boolean", True, ua.VariantType.Boolean)
    temperature = await scalar_d.add_variable(ns, "Double", 60.0, ua.VariantType.Double)

    for v in (counter, running, temperature):
        await v.set_writable()

    print(f"OPC-UA simulator listening on opc.tcp://0.0.0.0:{port}/freeopcua/server/")
    async with server:
        start = time.time()
        i = 0
        running_state = True
        last_flip = start
        while True:
            i += 1
            await counter.write_value(ua.Variant(i, ua.VariantType.Int32))
            elapsed = time.time() - start
            temp = 60.0 + 5.0 * math.sin(elapsed / 7.0) + random.uniform(-0.3, 0.3)
            await temperature.write_value(ua.Variant(temp, ua.VariantType.Double))
            if time.time() - last_flip > 30:
                running_state = not running_state
                last_flip = time.time()
                await running.write_value(ua.Variant(running_state, ua.VariantType.Boolean))
            await asyncio.sleep(period)


if __name__ == "__main__":
    asyncio.run(main())
