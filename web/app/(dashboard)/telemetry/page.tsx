"use client";

import { useEffect, useState } from "react";
import {
  LineChart, Line, XAxis, YAxis, Tooltip, ResponsiveContainer, CartesianGrid,
} from "recharts";

type Point = { t: string; avg: number; min: number; max: number; n: number };

export default function TelemetryPage() {
  const [data, setData] = useState<Point[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    // Demo data while no auth/api is wired; real impl reads /v1/.../series
    const now = Date.now();
    setData(
      Array.from({ length: 60 }, (_, i) => ({
        t: new Date(now - (60 - i) * 60000).toISOString(),
        avg: 60 + 8 * Math.sin(i / 6) + Math.random() * 2,
        min: 55,
        max: 70,
        n: 60,
      })),
    );
    setLoading(false);
  }, []);

  if (loading) return <div className="text-slate-500">Đang tải...</div>;

  return (
    <div>
      <h1 className="text-2xl font-semibold mb-4">Telemetry — temperature_c</h1>
      <div className="h-96 rounded-lg border border-slate-200 bg-white p-4">
        <ResponsiveContainer width="100%" height="100%">
          <LineChart data={data}>
            <CartesianGrid strokeDasharray="3 3" stroke="#e2e8f0" />
            <XAxis
              dataKey="t"
              tickFormatter={(v) => new Date(v).toLocaleTimeString("vi-VN", { hour: "2-digit", minute: "2-digit" })}
              tick={{ fontSize: 12 }}
            />
            <YAxis tick={{ fontSize: 12 }} />
            <Tooltip
              labelFormatter={(v) => new Date(v).toLocaleString("vi-VN")}
              formatter={(v: number) => v.toFixed(2)}
            />
            <Line type="monotone" dataKey="avg" stroke="#2563eb" dot={false} strokeWidth={2} />
          </LineChart>
        </ResponsiveContainer>
      </div>
    </div>
  );
}
