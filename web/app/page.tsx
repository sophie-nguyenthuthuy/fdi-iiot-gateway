import Link from "next/link";

export default function Home() {
  return (
    <main className="container py-16">
      <h1 className="text-3xl font-semibold mb-2">FDI IIoT Gateway</h1>
      <p className="text-slate-600 mb-8">
        Bảng điều khiển dành cho nhà máy FDI tại các khu công nghiệp Việt Nam.
      </p>
      <div className="flex gap-3">
        <Link
          href="/fleet"
          className="rounded-md bg-brand-600 text-white px-4 py-2 text-sm hover:bg-brand-700"
        >
          Xem đội cổng thiết bị
        </Link>
        <a
          href="/api/auth/signin"
          className="rounded-md border border-slate-300 px-4 py-2 text-sm hover:bg-slate-50"
        >
          Đăng nhập
        </a>
      </div>
    </main>
  );
}
