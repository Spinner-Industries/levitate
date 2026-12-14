"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { api, AdminUser } from "@/lib/api";
import { RoleBadge, SignInBadge, SuspendedBadge } from "@/app/admin/users/badges";

const PAGE_SIZE = 50;

export default function AdminUsersPage() {
  const [rows, setRows] = useState<AdminUser[]>([]);
  const [total, setTotal] = useState(0);
  const [search, setSearch] = useState("");
  const [query, setQuery] = useState("");
  const [offset, setOffset] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  // Search hits the API, so debounce it rather than firing a request per keystroke.
  useEffect(() => {
    const timer = setTimeout(() => {
      setQuery(search.trim());
      setOffset(0);
    }, 300);
    return () => clearTimeout(timer);
  }, [search]);

  useEffect(() => {
    setLoading(true);
    setError("");
    api.listAdminUsers({ q: query, limit: PAGE_SIZE, offset })
      .then((page) => {
        setRows(page.users);
        setTotal(page.total);
      })
      .catch((reason) => setError(!(reason instanceof Error) ? "Failed to load users." : reason.message.includes("401") ? "Sign in to manage users." : reason.message.includes("403") ? "An admin account is required." : reason.message))
      .finally(() => setLoading(false));
  }, [query, offset]);

  const last = Math.min(offset + rows.length, total);
  return <div className="space-y-5">
    <div>
      <h1 className="text-3xl font-bold">Users</h1>
      <p className="mt-1 text-sm text-gray-500">Every account, newest first. Open one to rename it, change its role, suspend it or delete it.</p>
    </div>
    <input
      aria-label="Search users"
      placeholder="Search name or email"
      className="w-full max-w-md rounded border p-2 text-sm"
      value={search}
      onChange={(event) => setSearch(event.target.value)}
    />
    {error && <p role="alert" className="text-red-600">{error}</p>}
    {loading && rows.length === 0 ? <div className="h-40 animate-pulse rounded-lg bg-gray-100" /> : !error && <>
      {rows.length === 0 ? <p className="text-sm text-gray-500">No users match this search.</p> : <div className="overflow-x-auto rounded-lg border">
        <table className={`w-full text-sm ${loading ? "opacity-60" : ""}`}>
          <thead className="bg-gray-50">
            <tr className="border-b text-left">
              <th scope="col" className="p-2">Name</th>
              <th scope="col" className="p-2">Email</th>
              <th scope="col" className="p-2">Role</th>
              <th scope="col" className="p-2">Sign-in</th>
              <th scope="col" className="p-2">Status</th>
              <th scope="col" className="p-2">Joined</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => <tr key={row.id} className="border-b last:border-0 hover:bg-gray-50">
              <td className="p-2"><Link href={`/admin/users/${row.id}`} className="text-blue-700 hover:underline">{row.name || <span className="italic text-gray-500">No name</span>}</Link></td>
              <td className="p-2 text-gray-700">{row.email || "—"}</td>
              <td className="p-2"><RoleBadge role={row.role} /></td>
              <td className="p-2"><SignInBadge method={row.sign_in_method} /></td>
              <td className="p-2">{row.suspended_at ? <span title={row.suspension_reason ?? undefined}><SuspendedBadge /></span> : <span className="text-gray-500">active</span>}</td>
              <td className="p-2 text-gray-500">{new Date(row.created_at).toLocaleDateString()}</td>
            </tr>)}
          </tbody>
        </table>
      </div>}
      <div className="flex items-center gap-3 text-sm text-gray-600">
        <span>{total === 0 ? "0 users" : `${offset + 1}–${last} of ${total}`}</span>
        <button type="button" disabled={loading || offset === 0} onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))} className="h-9 rounded border px-3 disabled:opacity-40">Previous</button>
        <button type="button" disabled={loading || last >= total} onClick={() => setOffset(offset + PAGE_SIZE)} className="h-9 rounded border px-3 disabled:opacity-40">Next</button>
      </div>
    </>}
  </div>;
}
