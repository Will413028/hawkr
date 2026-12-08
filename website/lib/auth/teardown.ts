import type { QueryClient } from "@tanstack/react-query";

const IDENTITY_FREE_NAMESPACE = "products";

function isIdentityBoundQuery(query: {
	queryKey: readonly unknown[];
}): boolean {
	return (
		query.queryKey[0] !== IDENTITY_FREE_NAMESPACE &&
		query.queryKey[0] !== "session"
	);
}

export function shouldTeardownPrivateCache(
	prevAccountId: string | undefined,
	nextAccountId: string | undefined,
): boolean {
	if (prevAccountId === undefined) return false;
	return nextAccountId !== prevAccountId;
}

export async function teardownPrivateCache(
	queryClient: QueryClient,
): Promise<void> {
	await queryClient.cancelQueries();
	const purged = queryClient.getQueryCache().findAll({
		predicate: isIdentityBoundQuery,
	});
	queryClient.removeQueries({ predicate: isIdentityBoundQuery });
	console.warn("[auth] private cache purged on identity change", {
		removedQueryCount: purged.length,
		removedNamespaces: [...new Set(purged.map((q) => String(q.queryKey[0])))],
	});
}
