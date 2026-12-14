"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

const TABS = [
  { href: "/admin/science", label: "Recent papers" },
  { href: "/admin/science/studies", label: "Studies" },
];

export default function ScienceTabs() {
  const pathname = usePathname();
  return <div className="space-y-4">
    <div>
      <h1 className="text-3xl font-bold">Science</h1>
      <p className="mt-1 text-sm text-gray-500">Find recent papers, have Claude draft a summary, then review and publish it. Nothing reaches users until you publish.</p>
    </div>
    <nav aria-label="Science sections" className="flex gap-1 border-b">
      {TABS.map((tab) => {
        const active = pathname === tab.href;
        return <Link key={tab.href} href={tab.href} aria-current={active ? "page" : undefined} className={`-mb-px border-b-2 px-4 py-2 text-sm ${active ? "border-blue-700 font-medium text-gray-900" : "border-transparent text-gray-600 hover:text-gray-900"}`}>{tab.label}</Link>;
      })}
    </nav>
  </div>;
}
