import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { NuqsTestingAdapter } from "nuqs/adapters/testing";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { withAppRouter } from "../../tests/mocks/app-router";
import { DelegatedSessionContext } from "./state/DelegatedSessionContext";

const READ_CAPABILITIES = [
	"orders.read",
	"products.read",
	"posts.read",
	"storefront.read",
];

const UNAUTHORIZED = "不在本次代行授權範圍";

const probe = vi.hoisted(() => ({ mounts: {} as Record<string, number> }));

function stubModule(name: string) {
	return async () => {
		const react = await import("react");
		const Component = () => {
			probe.mounts[name] = (probe.mounts[name] ?? 0) + 1;
			return react.createElement("p", null, `PROBE:${name}`);
		};
		return name === "products"
			? { ProductsPage: Component }
			: { default: Component };
	};
}

vi.mock("@/features/seller-center/products", stubModule("products"));
vi.mock(
	"@/features/seller-center/posts/SellerPostsClient",
	stubModule("posts"),
);
vi.mock(
	"@/features/seller-center/profile/SellerProfileClient",
	stubModule("storefront"),
);

import PostsRoute from "../../app/(delegated)/adm/[storeId]/posts/page";
import ProductsRoute from "../../app/(delegated)/adm/[storeId]/products/page";
import StorefrontRoute from "../../app/(delegated)/adm/[storeId]/storefront/page";
import DelegatedOrdersPage from "./orders/DelegatedOrdersPage";

function sessionStub(capabilities: string[]) {
	return {
		summary: {
			sessionId: "7494590778405027840",
			displayCode: "OPS-ABCDEFGHIJKLM",
			target: {
				storeId: "2685914682",
				sellerAccountId: "2685914682",
				storeName: "梨山盛花園",
			},
			actor: { adminId: "1", displayName: "alexis" },
			reason: { code: "SUPPORT", label: "協助賣家" },
			caseReference: null,
			capabilities,
			issuedAt: "2026-08-16T04:00:00.000Z",
			expiresAt: "2026-08-16T04:30:00.000Z",
			status: "active" as const,
			revision: 0,
		},
		state: "active" as const,
		loading: false,
		now: Date.parse("2026-08-16T04:10:00.000Z"),
		capabilities,
		hasCapability: (capability: string) => capabilities.includes(capability),
		writesAllowed: true,
		registerWriteController: () => () => undefined,
		ending: false,
		endError: null,
		endSession: () => undefined,
		returnUrl: "https://adm.example/admin/merchants/2685914682",
		auditUrl:
			"https://adm.example/admin/delegated-operations/7494590778405027840",
		admOrigin: "https://adm.example",
	};
}

const NuqsAdapter = NuqsTestingAdapter as unknown as React.ComponentType<{
	searchParams?: string;
}>;

interface RenderResult {
	html: string;
	mounts: number;
	requests: number;
}

function render(
	node: React.ReactElement,
	capabilities: string[],
	probeName: string,
): RenderResult {
	probe.mounts[probeName] = 0;
	const spy = vi.spyOn(globalThis, "fetch");
	try {
		const client = new QueryClient({
			defaultOptions: { queries: { retry: false } },
		});
		const html = renderToStaticMarkup(
			React.createElement(
				QueryClientProvider,
				{ client },
				React.createElement(
					NuqsAdapter,
					{ searchParams: "" },
					withAppRouter(
						React.createElement(
							DelegatedSessionContext.Provider,
							{ value: sessionStub(capabilities) as never },
							node,
						),
					),
				),
			),
		);
		return {
			html,
			mounts: probe.mounts[probeName] ?? 0,
			requests: spy.mock.calls.length,
		};
	} finally {
		spy.mockRestore();
	}
}

const without = (capability: string) =>
	READ_CAPABILITIES.filter((entry) => entry !== capability);

afterEach(() => {
	probe.mounts = {};
});

describe.each([
	{
		face: "商品管理",
		capability: "products.read",
		Route: ProductsRoute,
		probeName: "products",
	},
	{
		face: "動態管理",
		capability: "posts.read",
		Route: PostsRoute,
		probeName: "posts",
	},
	{
		face: "商店設定",
		capability: "storefront.read",
		Route: StorefrontRoute,
		probeName: "storefront",
	},
])("$face（抽掉 $capability）", ({ capability, Route, probeName }) => {
	it("落在授權空狀態，賣家中心元件一次都沒有被實例化", () => {
		const denied = render(
			React.createElement(Route),
			without(capability),
			probeName,
		);
		expect(denied.html).toContain(UNAUTHORIZED);
		expect(denied.html).not.toContain(`PROBE:${probeName}`);
		expect(denied.mounts).toBe(0);
		expect(denied.requests).toBe(0);
	});

	it("核發之後照常渲染（反向鑑別：deny 那一格不是因為這面本來就畫不出來）", () => {
		const granted = render(
			React.createElement(Route),
			READ_CAPABILITIES,
			probeName,
		);
		expect(granted.html).toContain(`PROBE:${probeName}`);
		expect(granted.mounts).toBe(1);
		expect(granted.html).not.toContain(UNAUTHORIZED);
	});
});

describe("訂單管理（抽掉 orders.read）", () => {
	it("落在授權空狀態，整個訂單工作檯面都不畫", () => {
		const denied = render(
			React.createElement(DelegatedOrdersPage),
			without("orders.read"),
			"orders",
		);
		expect(denied.html).toContain(UNAUTHORIZED);
		expect(denied.html).not.toContain("訂單管理");
		expect(denied.requests).toBe(0);
	});

	it("核發之後照常渲染", () => {
		const granted = render(
			React.createElement(DelegatedOrdersPage),
			READ_CAPABILITIES,
			"orders",
		);
		expect(granted.html).toContain("訂單管理");
		expect(granted.html).not.toContain(UNAUTHORIZED);
	});
});
