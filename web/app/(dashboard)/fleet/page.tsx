import { getServerSession } from "next-auth";
import { authOptions } from "@/lib/auth";
import { api, type Gateway } from "@/lib/api";
import { StatusBadge } from "@/components/dashboard/StatusBadge";
import { formatRelative } from "@/lib/utils";
import { t } from "@/lib/i18n";

export const dynamic = "force-dynamic";

export default async function FleetPage() {
  const session = await getServerSession(authOptions);
  if (!session?.accessToken) {
    return (
      <div className="text-slate-600">
        <a className="text-brand-600 underline" href="/api/auth/signin">Đăng nhập</a> để xem.
      </div>
    );
  }
  let gateways: Gateway[] = [];
  try {
    gateways = await api.listGateways(session.accessToken);
  } catch (err) {
    return <div className="text-red-600">Không tải được danh sách: {String(err)}</div>;
  }

  return (
    <div>
      <header className="mb-6 flex items-baseline justify-between">
        <h1 className="text-2xl font-semibold tracking-tight">
          {t("fleet.title")}
        </h1>
        <span className="text-sm text-slate-500">{gateways.length} cổng</span>
      </header>

      {gateways.length === 0 ? (
        <p className="text-slate-500">{t("fleet.empty")}</p>
      ) : (
        <table className="w-full border-collapse text-sm">
          <thead>
            <tr className="text-left text-slate-500 border-b border-slate-200">
              <th className="py-2 px-3 font-medium">Gateway ID</th>
              <th className="py-2 px-3 font-medium">Site / Line</th>
              <th className="py-2 px-3 font-medium">Trạng thái</th>
              <th className="py-2 px-3 font-medium">{t("col.last_seen")}</th>
              <th className="py-2 px-3 font-medium">{t("col.version")}</th>
              <th className="py-2 px-3 font-medium">{t("col.buffer")}</th>
            </tr>
          </thead>
          <tbody>
            {gateways.map((g) => (
              <tr key={g.id} className="border-b border-slate-100 hover:bg-slate-50">
                <td className="py-2 px-3 font-mono text-xs">{g.id}</td>
                <td className="py-2 px-3">
                  <div>{g.site}</div>
                  <div className="text-slate-500 text-xs">{g.line}</div>
                </td>
                <td className="py-2 px-3"><StatusBadge status={g.status} /></td>
                <td className="py-2 px-3 text-slate-600">{formatRelative(g.last_seen)}</td>
                <td className="py-2 px-3 font-mono text-xs">{g.version}</td>
                <td className="py-2 px-3 text-slate-600 tabular-nums">{g.buffer_depth.toLocaleString()}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  );
}
