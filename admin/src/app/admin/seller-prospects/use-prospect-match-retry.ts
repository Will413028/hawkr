import { useState } from "react";
import type { ActionResult } from "@/lib/connect-action";
import { ShownError } from "@/lib/error-text";
import { keepConfirmed, matchFoundIds } from "./ProspectMatchDialog";

export type FailedAction = Extract<ActionResult, { ok: false }>;

export interface PendingMatch {
	ids: string[];
	confirmed: string[];
}

export function useProspectMatchRetry<T>({
	send,
	onFailure,
}: {
	send: (confirmedIds: string[]) => Promise<ActionResult<T>>;
	onFailure: (failure: FailedAction) => void;
}): {
	pending: PendingMatch | null;
	submit: () => Promise<ActionResult<T>>;
	confirm: (ids: string[]) => Promise<void>;
	cancel: () => void;
} {
	const [pending, setPending] = useState<PendingMatch | null>(null);

	const submit = async () => {
		const prior = pending?.confirmed ?? [];
		const result = await send(prior);
		if (result.ok) {
			setPending(null);
			return result;
		}
		const ids = matchFoundIds(result);
		if (ids) setPending({ ids, confirmed: keepConfirmed(prior, ids) });
		else onFailure(result);
		return result;
	};

	const confirm = async (ids: string[]) => {
		const result = await send(ids);
		if (result.ok) {
			setPending(null);
			return;
		}
		const nextIds = matchFoundIds(result);
		if (nextIds) {
			setPending({ ids: nextIds, confirmed: keepConfirmed(ids, nextIds) });
			return;
		}
		if (result.kind === "message" && result.reason) {
			setPending(null);
			onFailure(result);
			return;
		}
		throw new ShownError(result.text);
	};

	return { pending, submit, confirm, cancel: () => setPending(null) };
}
