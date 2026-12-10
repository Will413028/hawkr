"use client";

import * as React from "react";
import { queryKeys } from "@/lib/query/keys";
import { createDelegatedRepos } from "@/lib/seller-data/delegated-repos";
import {
	type SellerDataArea,
	type SellerDataScope,
	SellerDataScopeProvider,
} from "@/lib/seller-data/scope";
import { useDelegatedSession } from "./DelegatedSessionContext";
import { type DelegatedIdentity, delegatedIdentityOf } from "./session";

const AREA_READ_CAPABILITY: Record<SellerDataArea, string> = {
	storefront: "storefront.read",
	products: "products.read",
	posts: "posts.read",
	orders: "orders.read",
};

export default function DelegatedSellerDataProvider({
	storeId,
	children,
}: {
	storeId: string;
	children: React.ReactNode;
}) {
	const { summary, capabilities } = useDelegatedSession();
	const bundle = React.useMemo(() => createDelegatedRepos(storeId), [storeId]);

	const identity = React.useMemo<DelegatedIdentity>(
		() =>
			summary
				? delegatedIdentityOf(summary)
				: { adminId: "", storeId, issuedAt: "", revision: 0 },
		[storeId, summary],
	);

	const scope = React.useMemo<SellerDataScope>(
		() => ({
			mode: "delegated",
			repos: bundle.repos,
			keys: {
				storefront: () => queryKeys.delegated.storefront(identity),
				products: (params) => queryKeys.delegated.products(identity, params),
				posts: (_sellerId, params) =>
					queryKeys.delegated.posts(identity, params),
				orders: (params) => queryKeys.delegated.orders(identity, params),
				order: (orderNo, params) =>
					queryKeys.delegated.order(identity, orderNo, params),
				orderCounts: (params) =>
					queryKeys.delegated.orders(identity, { counts: true, ...params }),
			},
			canRead: (area) =>
				Boolean(summary) && capabilities.includes(AREA_READ_CAPABILITY[area]),
			ownerStoreId: storeId,
			ownerStoreName: summary?.target.storeName ?? null,
			hasCapability: (capability) => capabilities.includes(capability),
			delegatedCommands: {
				batchUnpublishProducts: (items, meta) =>
					bundle.products.batchUnpublish(items, meta),
				publishPost: (postId, meta, schedule) =>
					bundle.posts.publish(postId, meta, schedule),
			},
		}),
		[bundle, capabilities, identity, storeId, summary],
	);

	return (
		<SellerDataScopeProvider scope={scope}>{children}</SellerDataScopeProvider>
	);
}
