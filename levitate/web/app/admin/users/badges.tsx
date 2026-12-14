import { AdminUser } from "@/lib/api";

export function RoleBadge({ role }: { role: AdminUser["role"] }) {
  return <span className={`rounded px-2 py-0.5 text-xs font-medium ${role === "admin" ? "bg-purple-100 text-purple-800" : "bg-gray-100 text-gray-700"}`}>{role}</span>;
}

export function SignInBadge({ method }: { method: AdminUser["sign_in_method"] }) {
  return <span className={`rounded px-2 py-0.5 text-xs font-medium ${method === "apple" ? "bg-gray-900 text-white" : "bg-blue-100 text-blue-800"}`}>{method === "apple" ? "Apple" : "Password"}</span>;
}

export function SuspendedBadge() {
  return <span className="rounded bg-red-100 px-2 py-0.5 text-xs font-medium text-red-700">suspended</span>;
}
