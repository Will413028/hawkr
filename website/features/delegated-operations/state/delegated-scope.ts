import { delegatedTransport } from "@/lib/connect/transport";
import { queryKeys } from "@/lib/query/keys";
import {
	isOwnerOnlyCapability,
	type SellerDataArea,
	type SellerDataRepos,
	type SellerDataScope,
} from "@/lib/seller-data/scope";
import type { DelegatedIdentity, DelegatedSessionSummary } from "./session";

const AREA_READ_CAPABILITY: Record<SellerDataArea, string> = {
	storefront: "storefront.read",
	products: "products.read",
	posts: "posts.read",
	orders: "orders.read",
};

export function createDelegatedScope(args: {
	storeId: string;
	sessionId: string;
	repos: SellerDataRepos;
	identity: DelegatedIdentity;
	summary: DelegatedSessionSummary | null;
	capabilities: readonly string[];
}): SellerDataScope {
	const { storeId, sessionId, repos, identity, summary, capabilities } = args;
	return {
		mode: "delegated",
		repos,
		transport: delegatedTransport(),
		keys: {
			storefront: () => queryKeys.delegated.storefront(identity),
			products: (params) => queryKeys.delegated.products(identity, params),
			posts: (_sellerId, params) => queryKeys.delegated.posts(identity, params),
			orders: (params) => queryKeys.delegated.orders(identity, params),
			order: (orderNo, params) =>
				queryKeys.delegated.order(identity, orderNo, params),
			orderCounts: (params) =>
				queryKeys.delegated.orders(identity, { counts: true, ...params }),
		},
		canRead: (area) =>
			Boolean(summary) && capabilities.includes(AREA_READ_CAPABILITY[area]),
		ownerStoreId: storeId,
		workspaceBase: `/adm/${encodeURIComponent(sessionId)}`,
		ownerStoreName: summary?.target.storeName ?? null,
		delegationSessionId: sessionId,
		hasCapability: (capability) =>
			!isOwnerOnlyCapability(capability) && capabilities.includes(capability),
	};
}
