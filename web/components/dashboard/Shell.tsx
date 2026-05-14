import Link from "next/link";
import { t } from "@/lib/i18n";

export function DashboardShell({ children }: { children: React.ReactNode }) {
  return (
    <div className="min-h-screen grid grid-cols-[16rem_1fr]">
      <aside className="border-r border-slate-200 bg-white p-4">
        <Link href="/" className="flex items-center gap-2 px-2 py-1 mb-6">
          <span className="text-base font-semibold tracking-tight">FDI IIoT</span>
        </Link>
        <nav className="flex flex-col gap-1 text-sm">
          <NavLink href="/fleet">{t("nav.fleet")}</NavLink>
          <NavLink href="/sites">{t("nav.sites")}</NavLink>
          <NavLink href="/telemetry">{t("nav.telemetry")}</NavLink>
          <NavLink href="/alerts">{t("nav.alerts")}</NavLink>
        </nav>
      </aside>
      <main className="p-8">{children}</main>
    </div>
  );
}

function NavLink({ href, children }: { href: string; children: React.ReactNode }) {
  return (
    <Link
      href={href}
      className="rounded-md px-2 py-1.5 text-slate-700 hover:bg-slate-100"
    >
      {children}
    </Link>
  );
}
