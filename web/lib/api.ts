// Thin typed wrapper around the FDI API. Authenticated via the next-auth
// session — the access token is forwarded as a Bearer header.

import { z } from "zod";

const API_URL = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8081";

export const Gateway = z.object({
  id: z.string(),
  tenant_id: z.string(),
  site: z.string().nullish().transform((v) => v ?? ""),
  line: z.string().nullish().transform((v) => v ?? ""),
  status: z.enum(["online", "degraded", "offline"]),
  last_seen: z.string().nullable(),
  version: z.string().nullish().transform((v) => v ?? ""),
  buffer_depth: z.number().int().nonnegative(),
});
export type Gateway = z.output<typeof Gateway>;

export const TimeBucket = z.object({
  t: z.string(),
  avg: z.number(),
  min: z.number(),
  max: z.number(),
  n: z.number().int(),
});
export type TimeBucket = z.output<typeof TimeBucket>;

async function request<S extends z.ZodTypeAny>(
  path: string,
  token: string,
  schema: S,
): Promise<z.output<S>> {
  const res = await fetch(`${API_URL}${path}`, {
    headers: { Authorization: `Bearer ${token}` },
    cache: "no-store",
  });
  if (!res.ok) throw new Error(`api: ${res.status} ${path}`);
  return schema.parse(await res.json());
}

export const api = {
  listGateways: (token: string) =>
    request("/v1/gateways", token, z.array(Gateway)),

  series: (
    token: string,
    gw: string,
    source: string,
    tag: string,
    from: Date,
    to: Date,
    bucket = "1 minute",
  ) => {
    const qs = new URLSearchParams({
      from: from.toISOString(),
      to: to.toISOString(),
      bucket,
    });
    return request(
      `/v1/gateways/${encodeURIComponent(gw)}/tags/${encodeURIComponent(source)}/${encodeURIComponent(tag)}/series?${qs}`,
      token,
      z.array(TimeBucket),
    );
  },
};
