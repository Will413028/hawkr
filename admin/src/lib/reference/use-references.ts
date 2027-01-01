"use client";

import { useTransport } from "@connectrpc/connect-query";
import { useQueries } from "@tanstack/react-query";
import { type ReferenceKind, referenceLoaders } from "./loaders";
import type { ReferenceState } from "./text";

const REFERENCE_STALE_MS = 5 * 60_000;

export function useReferences(
	kind: ReferenceKind,
	ids: readonly string[],
): (id: string) => ReferenceState {
	const transport = useTransport();
	const unique = [...new Set(ids.filter((id) => id !== ""))];
	const queries = useQueries({
		queries: unique.map((id) => ({
			queryKey: ["reference", kind, id],
			queryFn: async () =>
				(await referenceLoaders(transport)[kind](id)) ?? null,
			staleTime: REFERENCE_STALE_MS,
		})),
	});
	const states = new Map(
		unique.map((id, index): [string, ReferenceState] => {
			const query = queries[index];
			const retry = () => void query.refetch();
			if (query.data === null) return [id, { status: "missing" }];
			if (query.data)
				return [
					id,
					query.data.deleted
						? { status: "deleted", record: query.data }
						: { status: "found", record: query.data },
				];
			if (query.isError && !query.isFetching)
				return [id, { status: "error", retry }];
			return [id, { status: "loading" }];
		}),
	);
	return (id) => states.get(id) ?? { status: "missing" };
}
