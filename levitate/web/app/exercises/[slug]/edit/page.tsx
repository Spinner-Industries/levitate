import { api } from "@/lib/api";
import { getSessionToken } from "@/lib/auth";
import { notFound } from "next/navigation";
import type { Metadata } from "next";
import EditForm from "./EditForm";

type Props = { params: Promise<{ slug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { slug } = await params;
  try {
    const { movement } = await api.getMovementBySlug(slug);
    return { title: `Edit ${movement.name} — Levitate` };
  } catch {
    return { title: "Edit Exercise — Levitate" };
  }
}

export default async function EditExercisePage({ params }: Props) {
  const { slug } = await params;

  let data;
  try {
    data = await api.getMovementBySlug(slug);
  } catch {
    notFound();
  }

  const { movement } = data;
  const signedIn = Boolean(await getSessionToken());

  return (
    <div className="space-y-6">
      <div>
        <a
          href={`/exercises/${slug}`}
          className="text-sm text-gray-500 hover:text-gray-700"
        >
          ← Back to {movement.name}
        </a>
        <h1 className="mt-2 text-3xl font-bold">Edit: {movement.name}</h1>
        <p className="mt-1 text-sm text-gray-500">
          Your changes will be submitted for review before going live.
        </p>
      </div>
      <EditForm movement={movement} slug={slug} signedIn={signedIn} />
    </div>
  );
}
