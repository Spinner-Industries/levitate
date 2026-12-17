import type { Metadata } from "next";
import Link from "next/link";
import "./globals.css";
import { getSessionToken } from "@/lib/auth";
import SignOutButton from "./sign-out-button";

export const metadata: Metadata = {
  title: "Levitate — Exercise Encyclopedia",
  description:
    "Community-driven exercise knowledge base: browse, edit, and contribute to the Levitate movement library.",
};

export default async function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  const token = await getSessionToken();
  const isSignedIn = Boolean(token);

  return (
    <html lang="en">
      <body className="min-h-screen bg-white text-gray-900 antialiased">
        <header className="border-b border-gray-200 px-4 sm:px-6 py-4 flex items-center justify-between gap-4">
          <Link href="/" className="text-xl font-bold tracking-tight">
            Levitate
          </Link>
          <nav className="flex flex-wrap items-center justify-end gap-x-4 gap-y-1">
            <Link
              href="/exercises"
              className="text-sm text-gray-500 hover:text-gray-900"
            >
              Exercises
            </Link>
            <Link
              href="/movements"
              className="text-sm text-gray-500 hover:text-gray-900"
            >
              Movements
            </Link>
            <Link
              href="/science"
              className="text-sm text-gray-500 hover:text-gray-900"
            >
              Science
            </Link>
            {isSignedIn ? (
              <>
                <Link
                  href="/plan/week"
                  className="text-sm text-gray-500 hover:text-gray-900"
                >
                  Week
                </Link>
                <Link
                  href="/settings/integrations"
                  className="text-sm text-gray-500 hover:text-gray-900"
                >
                  Integrations
                </Link>
                <Link
                  href="/admin/exercises"
                  className="text-sm text-gray-500 hover:text-gray-900"
                >
                  Admin
                </Link>
                <SignOutButton />
              </>
            ) : (
              <Link
                href="/sign-in"
                className="text-sm text-gray-500 hover:text-gray-900"
              >
                Sign in
              </Link>
            )}
          </nav>
        </header>
        <main className="mx-auto max-w-4xl px-6 py-8">{children}</main>
      </body>
    </html>
  );
}
