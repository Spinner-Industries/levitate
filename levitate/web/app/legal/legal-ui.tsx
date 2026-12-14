// Shared presentation for the legal pages. The operator's name and support
// address come from configuration (lib/operator.mjs), so a deployment that sets
// none names no one.
import { operatorDetails } from "@/lib/operator.mjs";

export const NO_SUPPORT_EMAIL = "[contact address not configured]";
export const LAST_UPDATED = "August 20, 2026";

export function LegalPage({
  title,
  children,
  lastUpdated = LAST_UPDATED,
}: {
  title: string;
  children: React.ReactNode;
  lastUpdated?: string;
}) {
  return (
    <article className="space-y-6">
      <header className="space-y-2">
        <h1 className="text-4xl font-bold">{title}</h1>
        <p className="text-sm text-gray-500">Last updated: {lastUpdated}</p>
      </header>
      {children}
    </article>
  );
}

export function Section({
  heading,
  children,
}: {
  heading: string;
  children: React.ReactNode;
}) {
  return (
    <section className="space-y-3">
      <h2 className="text-xl font-semibold border-b border-gray-200 pb-1">
        {heading}
      </h2>
      {children}
    </section>
  );
}

export function P({ children }: { children: React.ReactNode }) {
  return <p className="text-gray-700 leading-relaxed">{children}</p>;
}

export function Bullets({ items }: { items: React.ReactNode[] }) {
  return (
    <ul className="list-disc pl-6 space-y-1 text-gray-700 leading-relaxed">
      {items.map((item, i) => (
        <li key={i}>{item}</li>
      ))}
    </ul>
  );
}

export function SupportLink({
  className = "text-blue-600 hover:underline",
}: {
  className?: string;
}) {
  const { supportEmail } = operatorDetails();
  if (!supportEmail) return <>{NO_SUPPORT_EMAIL}</>;
  return (
    <a href={`mailto:${supportEmail}`} className={className}>
      {supportEmail}
    </a>
  );
}
