import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { delegatedTransport } from "@/lib/connect/transport";
import { queryKeys } from "@/lib/query/keys";
import {
	type DelegationCapability,
	isOwnerOnlyCapability,
	type SellerDataArea,
	type SellerDataScope,
} from "@/lib/seller-data/scope";
import type { DelegatedIdentity, DelegatedSessionSummary } from "./session";

const AREA_READ_CAPABILITY: Record<SellerDataArea, DelegationCapability> = {
	storefront: Capability.STOREFRONT_READ,
	products: Capability.PRODUCTS_READ,
	posts: Capability.POSTS_READ,
	orders: Capability.ORDERS_READ,
};

export function createDelegatedScope(args: {
	storeId: string;
	sessionId: string;
	identity: DelegatedIdentity;
	summary: DelegatedSessionSummary | null;
	capabilities: readonly DelegationCapability[];
	actingNotice: string;
}): SellerDataScope {
	const { storeId, sessionId, identity, summary, capabilities } = args;
	return {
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
		actingNotice: args.actingNotice,
		revalidatePublicProfile: async () => {
			const { revalidateOwnSellerProfile } = await import(
				"@/lib/seller/public-profile-actions"
			);
			await revalidateOwnSellerProfile(sessionId);
		},
		hasCapability: (capability) =>
			!isOwnerOnlyCapability(capability) && capabilities.includes(capability),
	};
}
