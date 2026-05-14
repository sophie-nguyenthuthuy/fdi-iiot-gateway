import "./globals.css";
import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "FDI IIoT Gateway",
  description: "Quản lý cổng IIoT cho nhà máy FDI Việt Nam",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="vi" suppressHydrationWarning>
      <body className="min-h-screen antialiased">{children}</body>
    </html>
  );
}
