"use client";

import { useState } from "react";
export { selectionKey } from "@/lib/inline-confirm.mjs";

type Pending = { id?: string; message: string; action: string; run: () => unknown };

// window.confirm returns false without asking where native dialogs are
// suppressed (the Claude desktop browser pane among them), so the action
// silently never ran. Destructive admin actions ask inline instead.
export function useInlineConfirm() {
	const [pending, setPending] = useState<Pending | null>(null);
	return {
		pending,
		// `id` ties the prompt to one row, so only that row's <InlineConfirm id> shows it.
		// Bulk actions pass selectionKey(rows) and render the prompt with the live
		// selection's key, so it vanishes when the selection changes.
		ask: (message: string, action: string, run: () => unknown, id?: string) => setPending({ id, message, action, run }),
		cancel: () => setPending(null),
		accept: () => { const current = pending; setPending(null); current?.run(); },
	};
}

export type InlineConfirmState = ReturnType<typeof useInlineConfirm>;

export function InlineConfirm({ state, id }: { state: InlineConfirmState; id?: string }) {
	const { pending } = state;
	if (!pending || pending.id !== id) return null;
	return <div role="alertdialog" aria-label="Confirm action" className="flex basis-full flex-wrap items-center gap-2 rounded border border-red-200 bg-red-50 p-3 text-left text-sm">
		<span className="flex-1 whitespace-pre-line text-gray-800">{pending.message}</span>
		<button type="button" onClick={state.accept} className="h-9 rounded bg-red-700 px-3 font-medium text-white">{pending.action}</button>
		<button type="button" onClick={state.cancel} className="h-9 rounded border bg-white px-3 font-medium text-gray-700">Cancel</button>
	</div>;
}
