import assert from "node:assert/strict";
import { mock, test } from "node:test";
import { create } from "@bufbuild/protobuf";
import {
	type Favorite,
	FavoriteSchema,
} from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import { ProductAvailability } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";

function favorite(id: string, deleted = false): Favorite {
	return create(FavoriteSchema, {
		product: {
			id,
			name: deleted ? "" : "彰化溪州珍珠芭樂",
			image: deleted
				? undefined
				: { uriTemplate: "https://media.example/i/{preset}/product.png" },
			availability: deleted
				? ProductAvailability.UNSPECIFIED
				: ProductAvailability.IN_STOCK,
			deleted,
		},
	});
}

const EMPTY_STATE = "還沒有收藏商品";

async function renderOverview(items: Favorite[]): Promise<string> {
	mock.reset();
	mock.module("@/lib/auth/zone-identity", {
		exports: {
			useZoneIdentity: () => ({ accountId: "7", nickname: "阿明" }),
		},
	});
	mock.module("@/components/shared/AppImage", {
		exports: {
			default: (props: { src?: string; alt?: string }) =>
				React.createElement("img", { src: props.src, alt: props.alt }),
		},
	});
	mock.module("@/components/shared/Link", {
		exports: {
			default: (props: {
				href?: unknown;
				className?: string;
				children?: React.ReactNode;
			}) =>
				React.createElement(
					"a",
					{ href: String(props.href ?? ""), className: props.className },
					props.children,
				),
		},
	});
	mock.module("@/lib/hooks/useAccount", {
		exports: {
			useCoupons: () => ({ my: [] }),
			useMemberCards: () => ({ cards: [] }),
			useFollowing: () => ({ items: [] }),
			useFavorites: () => ({
				items,
				loading: false,
				error: null,
				remove: () => {},
			}),
		},
	});
	mock.module("@/lib/hooks/useBuyerOrders", {
		exports: {
			useBuyerOrderCounts: () => undefined,
			useBuyerOrderList: () => ({
				orders: [],
				loading: false,
				error: null,
				retry: async () => {},
			}),
		},
	});
	mock.module("@/features/account/screens/orders/BuyerOrderRow", {
		exports: { default: () => null },
	});
	mock.module("@/features/account/screens/orders/OrderQuickActionDrawer", {
		exports: { default: () => null },
	});
	mock.module("@/features/seller/payouts/PayoutsAccountEntry", {
		exports: { default: () => null },
	});
	mock.module("@/features/seller/measures/MeasuresAccountEntry", {
		exports: { default: () => null },
	});
	const { default: AccountOverviewClient } = await import(
		`@/features/account/screens/overview/AccountOverviewClient?t=${Math.random()}`
	);
	const { NextIntlClientProvider } = await import("next-intl");
	const { defaultLocale, messagesFor } = await import("@/lib/intl/config");
	return renderToStaticMarkup(
		React.createElement(NextIntlClientProvider, {
			locale: defaultLocale,
			messages: messagesFor(defaultLocale),
			children: React.createElement(AccountOverviewClient),
		}),
	);
}

test("有收藏且載得到：照常畫卡片，不出現空狀態", async () => {
	const html = await renderOverview([favorite("100")]);
	assert.ok(html.includes("彰化溪州珍珠芭樂"), "卡片應該畫出來");
	assert.ok(!html.includes(EMPTY_STATE), "有卡片就不該說沒有收藏");
});

test("已刪除商品不畫進回購軌，也不宣稱買家沒有收藏", async () => {
	const html = await renderOverview([favorite("100", true)]);
	assert.ok(!html.includes(EMPTY_STATE));
	assert.ok(!html.includes("/products/100"));
});

test("真的沒有收藏：維持原本的「還沒有收藏商品。」", async () => {
	const html = await renderOverview([]);
	assert.ok(html.includes(EMPTY_STATE), "空收藏的空狀態是實話，要保留");
});

test("已刪除商品不阻止其他商品顯示", async () => {
	const html = await renderOverview([favorite("100"), favorite("200", true)]);
	assert.ok(html.includes("彰化溪州珍珠芭樂"), "載得到的照畫");
	assert.ok(!html.includes("/products/200"));
	assert.ok(!html.includes(EMPTY_STATE));
});
