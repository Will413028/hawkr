"use client";

import { createClient, type Transport } from "@connectrpc/connect";
import type { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { MediaAppService } from "@hawkr/api/gen/hawkr/media/v1alpha1/media_pb";
import { SellerAppService } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { SocialAppService } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import * as React from "react";
import { authedTransport } from "@/lib/connect/transport";
import { useQueryIdentity } from "@/lib/hooks/useQueryIdentity";
import {
	createMediaUploadRepo,
	type MediaUploadRepo,
} from "@/lib/media/upload";
import { createProductRepo, type ProductRepo } from "@/lib/products/repo";
import { queryKeys } from "@/lib/query/keys";
import {
	createSellerPostRepo,
	createSellerStorefrontRepo,
	type SellerPostRepo,
	type SellerStorefrontRepo,
} from "@/lib/seller/repo";
import {
	createShippingProfileRepo,
	type ShippingProfileRepo,
} from "@/lib/seller/shipping-profile";

export type SellerDataArea = "storefront" | "products" | "posts" | "orders";

export type DelegationCapability = Exclude<Capability, Capability.UNSPECIFIED>;

export const OWNER_ONLY_CAPABILITIES = [
	"imageai.enhance",
	"reviews.read",
	"store.contact",
	"store.close",
	"account.profile",
	"comments.block",
	"orders.earnings",
	"orders.export",
	"orders.message_buyer",
	"orders.view_recipient",
	"orders.after_sales",
	"orders.buyer_link",
	"products.public_link",
	"store.state",
] as const;

export type OwnerOnlyCapability = (typeof OWNER_ONLY_CAPABILITIES)[number];

export type ScopeCapability = DelegationCapability | OwnerOnlyCapability;

export function isOwnerOnlyCapability(
	capability: ScopeCapability,
): capability is OwnerOnlyCapability {
	return typeof capability === "string";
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
	transport: Transport;
	keys: SellerDataKeys;

	canRead(area: SellerDataArea, sellerGate: boolean): boolean;

	ownerStoreId: string | null;

	workspaceBase: string;

	ownerStoreName: string | null;

	actingNotice: string | null;

	revalidatePublicProfile(): Promise<void>;

	hasCapability(capability: ScopeCapability): boolean;
}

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
			workspaceBase: "/seller-center",
			ownerStoreName: null,
			actingNotice: null,
			revalidatePublicProfile: async () => {
				const { revalidateOwnSellerProfile } = await import(
					"@/lib/seller/public-profile-actions"
				);
				await revalidateOwnSellerProfile();
			},
			hasCapability: () => true,
		}),
		[identity],
	);

	return injected ?? sellerScope;
}

function useTransportRepo<T>(create: (transport: Transport) => T): T {
	const { transport } = useSellerDataScope();
	return React.useMemo(() => create(transport), [create, transport]);
}

const storefrontRepoOn = (transport: Transport) =>
	createSellerStorefrontRepo(() => createClient(SellerAppService, transport));

const postRepoOn = (transport: Transport) =>
	createSellerPostRepo(() => createClient(SocialAppService, transport));

const mediaUploadRepoOn = (transport: Transport) =>
	createMediaUploadRepo(() => createClient(MediaAppService, transport));

export function useStorefrontRepo(): SellerStorefrontRepo {
	return useTransportRepo(storefrontRepoOn);
}

export function usePostRepo(): SellerPostRepo {
	return useTransportRepo(postRepoOn);
}

export function useMediaUploadRepo(): MediaUploadRepo {
	return useTransportRepo(mediaUploadRepoOn);
}

export function useShippingProfileRepo(): ShippingProfileRepo {
	return useTransportRepo(createShippingProfileRepo);
}

export function useProductRepo(): ProductRepo {
	return useTransportRepo(createProductRepo);
}
