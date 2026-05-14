// Minimal Vietnamese/English string table. Real product uses next-intl with
// JSON files per locale; this is enough to render the scaffolded pages.

type Lang = "vi" | "en";

const dict: Record<string, Record<Lang, string>> = {
  "nav.fleet":      { vi: "Cổng thiết bị", en: "Fleet" },
  "nav.sites":      { vi: "Nhà máy",       en: "Sites" },
  "nav.telemetry":  { vi: "Dữ liệu",       en: "Telemetry" },
  "nav.alerts":     { vi: "Cảnh báo",      en: "Alerts" },
  "fleet.title":    { vi: "Cổng thiết bị tại nhà máy", en: "Factory gateways" },
  "fleet.empty":    { vi: "Chưa có cổng nào đăng ký.", en: "No gateways registered yet." },
  "status.online":  { vi: "Hoạt động",     en: "Online" },
  "status.degraded":{ vi: "Suy giảm",      en: "Degraded" },
  "status.offline": { vi: "Mất kết nối",   en: "Offline" },
  "col.last_seen":  { vi: "Lần thấy cuối", en: "Last seen" },
  "col.version":    { vi: "Phiên bản",     en: "Version" },
  "col.buffer":     { vi: "Bộ đệm",        en: "Buffer" },
};

export function t(key: string, lang: Lang = "vi"): string {
  return dict[key]?.[lang] ?? key;
}
