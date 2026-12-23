import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { NuqsTestingAdapter } from "nuqs/adapters/testing";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { withAppRouter } from "../../tests/mocks/app-router";
import { DelegatedSessionContext } from "./state/DelegatedSessionContext";

const READ_CAPABILITIES = [
	Capability.ORDERS_READ,
	Capability.PRODUCTS_READ,
	Capability.POSTS_READ,
	Capability.STOREFRONT_READ,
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

import PostsRoute from "../../app/(delegated)/adm/[sessionId]/posts/page";
import ProductsRoute from "../../app/(delegated)/adm/[sessionId]/products/page";
import StorefrontRoute from "../../app/(delegated)/adm/[sessionId]/storefront/page";

function sessionStub(capabilities: Capability[]) {
	return {
		summary: {
			sessionId: "0196a2b0-0000-7000-8000-000000000001",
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
		hasCapability: (capability: Capability) =>
			capabilities.includes(capability),
		writesAllowed: true,
		ending: false,
		endError: null,
		endSession: () => undefined,
		returnUrl: "https://adm.example/admin/merchants/2685914682",
		auditUrl:
			"https://adm.example/admin/delegated-operations/0196a2b0-0000-7000-8000-000000000001",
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
	capabilities: Capability[],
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

const without = (capability: Capability) =>
	READ_CAPABILITIES.filter((entry) => entry !== capability);

afterEach(() => {
	probe.mounts = {};
});

describe.each([
	{
		face: "商品管理",
		capability: Capability.PRODUCTS_READ,
		Route: ProductsRoute,
		probeName: "products",
	},
	{
		face: "動態管理",
		capability: Capability.POSTS_READ,
		Route: PostsRoute,
		probeName: "posts",
	},
	{
		face: "商店設定",
		capability: Capability.STOREFRONT_READ,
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
