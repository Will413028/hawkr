"use client";

import * as React from "react";
import type { DelegatedMutationMeta } from "@/lib/api/delegated";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import { type MediaUploadRepo, mediaUploadRepo } from "@/lib/media/upload";
import { type OrderRepo, orderRepo } from "@/lib/orders/repo";
import {
	type SellerProductRepo,
	sellerProductRepo,
} from "@/lib/products/seller-repo";
import { queryKeys } from "@/lib/query/keys";
import {
	type SellerPostRepo,
	type SellerStorefrontRepo,
	sellerPostRepo,
	sellerStorefrontRepo,
} from "@/lib/seller/repo";

export type SellerDataArea = "storefront" | "products" | "posts" | "orders";

export const OPERATION_REASON_MAX = 100;

export interface SellerMutationChange {
	field: string;
	before: string;
	after: string;
}

export interface SellerMutationRequest {
	title: string;

	intent: string;
	hint?: string;

	changes?: readonly SellerMutationChange[];

	expectedVersion?: string;

	versionNote?: string;

	versionedItems?: readonly { label: string; version: string }[];

	auditNote?: string;
	confirmLabel: string;

	reasonPlaceholder?: string;

	initialReason?: string;
	initialNotifySeller?: boolean;
}

export type SellerMutationDecision =
	| { ok: true; meta?: DelegatedMutationMeta }
	| { ok: false };

export interface SellerDelegatedCommands {
	batchUnpublishProducts(
		items: readonly { productId: string; expectedVersion: string }[],
		meta: DelegatedMutationMeta,
	): Promise<{
		requested: number;
		succeeded: number;
		failed: number;
		results: readonly {
			productId: string;
			ok: boolean;
			code: number;
			auditLogId: string;
		}[];
	}>;
	publishPost(
		postId: string | number,
		meta: DelegatedMutationMeta,
		schedule?: { publishMode: string; scheduledPublishAt?: string },
	): Promise<void>;
}

export interface SellerDataRepos {
	storefront: SellerStorefrontRepo;
	products: SellerProductRepo;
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
	keys: SellerDataKeys;

	canRead(area: SellerDataArea, sellerGate: boolean): boolean;

	ownerStoreId: string | null;

	ownerStoreName: string | null;

	confirmMutation(
		request: SellerMutationRequest,
	): Promise<SellerMutationDecision>;

	delegatedCommands: SellerDelegatedCommands | null;

	hasCapability(capability: string): boolean;
}

export const sellerDataRepos: SellerDataRepos = {
	storefront: sellerStorefrontRepo,
	products: sellerProductRepo,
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
			ownerStoreName: null,
			confirmMutation: async () => ({ ok: true }),
			delegatedCommands: null,
			hasCapability: () => true,
		}),
		[identity],
	);

	return injected ?? sellerScope;
}
