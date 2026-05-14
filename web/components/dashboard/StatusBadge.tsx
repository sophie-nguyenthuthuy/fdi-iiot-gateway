import { t } from "@/lib/i18n";

type Status = "online" | "degraded" | "offline";

export function StatusBadge({ status }: { status: Status }) {
  return (
    <span className="inline-flex items-center text-xs font-medium text-slate-700">
      <span className={`status-dot status-dot--${status}`} />
      {t(`status.${status}`)}
    </span>
  );
}
