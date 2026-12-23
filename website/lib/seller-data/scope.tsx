"use client";

import type { Transport } from "@connectrpc/connect";
import * as React from "react";
import type { DelegatedMutationMeta } from "@/lib/api/delegated";
import { authedTransport } from "@/lib/connect/transport";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { type MediaUploadRepo, mediaUploadRepo } from "@/lib/media/upload";
import { type OrderRepo, orderRepo } from "@/lib/orders/repo";
import { createProductRepo, type ProductRepo } from "@/lib/products/repo";
import { queryKeys } from "@/lib/query/keys";
import {
	type SellerPostRepo,
	type SellerStorefrontRepo,
	sellerPostRepo,
	sellerStorefrontRepo,
} from "@/lib/seller/repo";
import {
	createShippingProfileRepo,
	type ShippingProfileRepo,
} from "@/lib/seller/shipping-profile";

export type SellerDataArea = "storefront" | "products" | "posts" | "orders";

export interface SellerDelegatedCommands {
	publishPost(
		postId: string | number,
		meta: DelegatedMutationMeta,
		schedule?: { publishMode: string; scheduledPublishAt?: string },
	): Promise<void>;
}

export type DelegationCapability =
	| "storefront.read"
	| "storefront.write"
	| "products.read"
	| "products.write"
	| "products.publish"
	| "products.delete"
	| "posts.read"
	| "posts.write"
	| "posts.publish"
	| "orders.read"
	| "media.upload";

export const OWNER_ONLY_CAPABILITIES = [
	"imageai.enhance",
	"reviews.read",
	"store.contact",
	"store.close",
	"account.profile",
] as const;

export type OwnerOnlyCapability = (typeof OWNER_ONLY_CAPABILITIES)[number];

export type ScopeCapability = DelegationCapability | OwnerOnlyCapability;

export function isOwnerOnlyCapability(
	capability: string,
): capability is OwnerOnlyCapability {
	return (OWNER_ONLY_CAPABILITIES as readonly string[]).includes(capability);
}

export interface SellerDataRepos {
	storefront: SellerStorefrontRepo;
	posts: SellerPostRepo;
	orders: OrderRepo;
	media: MediaUploadRepo;
}

export interface SellerDataKeys {
	storefront(): readonly unknown[];
	products(params?: Record<string, unknown>): readonly unknown[];
	posts(
		sellerId: string | number,
		params?: Record<string, unknown>,
	): readonly unknown[];
	orders(params?: Record<string, unknown>): readonly unknown[];
	order(
		orderNo: string | number,
		params?: Record<string, unknown>,
	): readonly unknown[];
	orderCounts(params?: Record<string, unknown>): readonly unknown[];
}

export interface SellerDataScope {
	mode: "seller" | "delegated";
	repos: SellerDataRepos;
	transport: Transport;
	keys: SellerDataKeys;

	canRead(area: SellerDataArea, sellerGate: boolean): boolean;

	ownerStoreId: string | null;

	workspaceBase: string | null;

	ownerStoreName: string | null;

	delegationSessionId: string | null;

	delegatedCommands: SellerDelegatedCommands | null;

	hasCapability(capability: ScopeCapability): boolean;
}

export const sellerDataRepos: SellerDataRepos = {
	storefront: sellerStorefrontRepo,
	posts: sellerPostRepo,
	orders: orderRepo,
	media: mediaUploadRepo,
};

const SellerDataScopeContext = React.createContext<SellerDataScope | null>(
	null,
);

export function SellerDataScopeProvider({
	scope,
	children,
}: {
	scope: SellerDataScope;
	children: React.ReactNode;
}) {
	return (
		<SellerDataScopeContext.Provider value={scope}>
			{children}
		</SellerDataScopeContext.Provider>
	);
}

export function useSellerDataScope(): SellerDataScope {
	const injected = React.useContext(SellerDataScopeContext);
	const identity = useQueryIdentity();

	const sellerScope = React.useMemo<SellerDataScope>(
		() => ({
			mode: "seller",
			repos: sellerDataRepos,
			transport: authedTransport(),
			keys: {
				storefront: () => queryKeys.seller.self(identity),
				products: (params) => queryKeys.seller.products(identity, params),
				posts: (sellerId, params) =>
					queryKeys.seller.posts(identity, sellerId, params),
				orders: (params) => queryKeys.seller.orders(identity, params),
				order: (orderNo, params) =>
					queryKeys.seller.order(identity, orderNo, params),
				orderCounts: (params) => queryKeys.seller.orderCounts(identity, params),
			},
			canRead: (_area, sellerGate) => sellerGate,
			ownerStoreId: null,
			workspaceBase: null,
			ownerStoreName: null,
			delegationSessionId: null,
			delegatedCommands: null,
			hasCapability: () => true,
		}),
		[identity],
	);

	return injected ?? sellerScope;
}

export function useShippingProfileRepo(): ShippingProfileRepo {
	const { transport } = useSellerDataScope();
	return React.useMemo(() => createShippingProfileRepo(transport), [transport]);
}

export function useProductRepo(): ProductRepo {
	const { transport } = useSellerDataScope();
	return React.useMemo(() => createProductRepo(transport), [transport]);
}
