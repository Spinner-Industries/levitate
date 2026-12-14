import type { ReactNode } from "react";
import AdminNav from "@/app/admin/admin-nav";

export default function AdminLayout({ children }: { children: ReactNode }) {
  return (
    <div className="relative left-1/2 flex w-[calc(100vw-3rem)] -translate-x-1/2 flex-col gap-6 md:flex-row md:gap-8">
      <nav className="w-full shrink-0 md:w-48">
        <p className="mb-3 text-xs font-semibold uppercase tracking-wide text-gray-500">
          Admin
        </p>
        <AdminNav />
      </nav>
      <div className="min-w-0 flex-1">{children}</div>
    </div>
  );
}
