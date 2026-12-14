import { SupportLink } from "../legal/legal-ui";

// Read the support address from configuration per request, never at build time.
export const dynamic = "force-dynamic";

export default function SupportPage() {
  return (
    <div className="space-y-4">
      <h1 className="text-4xl font-bold">Support</h1>
      <p className="text-lg text-gray-600">
        For help with Levitate, email us at{" "}
        <SupportLink className="text-blue-600 underline hover:text-blue-800" />
        .
      </p>
    </div>
  );
}
