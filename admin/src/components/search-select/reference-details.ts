import type { ReferenceKind } from "@/lib/reference/loaders";
import { referenceText } from "@/lib/reference/text";
import { useReferences } from "@/lib/reference/use-references";
import type { Choice } from "./types";

export function referenceDetails(kind: ReferenceKind) {
	return function useReferenceDetails(
		ids: readonly string[],
	): ReadonlyMap<string, Choice> {
		const stateOf = useReferences(kind, ids);
		return new Map(
			ids.map((id) => {
				const state = stateOf(id);
				const record = state.status === "found" ? state.record : undefined;
				return [
					id,
					{
						id,
						name: referenceText(kind, state),
						detail: record?.code ? `店家代碼 ${record.code}` : undefined,
						accountId: record?.accountId,
						retry: state.status === "error" ? state.retry : undefined,
					},
				];
			}),
		);
	};
}
