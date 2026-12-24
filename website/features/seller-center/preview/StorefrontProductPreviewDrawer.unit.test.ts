/** @vitest-environment jsdom */

import { Code, ConnectError } from "@connectrpc/connect";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { PublicStoreView } from "@/lib/seller/public-store";

const mocks = vi.hoisted(() => {
	const state = {
		calls: 0,
		impl: (): Promise<unknown> => Promise.resolve({ id: "9" }),
	};
	const repo = {
		get: () => {
			state.calls += 1;
			return state.impl();
		},
	};
	return { state, repo };
});
vi.mock("next-intl", () => ({
	useTranslations: () => (key: string) =>
		({
			previewUnavailableTitle: "目前無法預覽這項商品",
			previewUnavailableBody: "請稍後再試。",
		})[key] ?? key,
}));
vi.mock("@/lib/seller-data/scope", () => ({
	useProductRepo: () => mocks.repo,
}));
vi.mock("@/lib/catalog/public", () => ({
	listCategories: vi.fn().mockResolvedValue([]),
}));
vi.mock("@/lib/reviews/repo", () => ({
	fetchProductReviewsPage: vi
		.fn()
		.mockResolvedValue({ reviews: [], nextPageToken: "" }),
	fetchProductReviewStats: vi.fn().mockResolvedValue({ totalCount: 0 }),
}));
vi.mock("@/components/shared/Drawer", () => ({
	Drawer: (props: { open: boolean; children: React.ReactNode }) =>
		props.open ? React.createElement("div", null, props.children) : null,
}));
vi.mock("@/features/product/ProductDetailLayout", () => ({
	default: (props: { sellerIntroSlot?: React.ReactNode }) =>
		props.sellerIntroSlot ?? null,
}));
vi.mock("@/features/product/components/ProductSellerIntro", () => ({
	default: (props: { seller?: { name?: string } }) =>
		React.createElement("span", null, props.seller?.name),
}));
vi.mock("@/features/product/deriveDetailLayoutProps", () => ({
	mapLiveReviews: () => ({ reviews: [], total: 0 }),
}));
vi.mock("@/lib/seller/storefront-preview", () => ({
	previewSellerRecord: (s: { name?: string }) => ({ name: s.name }),
	sellerProductPreviewView: () => ({}),
	previewStoreStats: () => ({ sellerStats: null, followerStats: null }),
}));

import StorefrontProductPreviewDrawer from "./StorefrontProductPreviewDrawer";

const store = { storeId: "700", storeCode: "123456" } as PublicStoreView;

const queryClient = new QueryClient();

function drawer(s: PublicStoreView) {
	return React.createElement(
		QueryClientProvider,
		{ client: queryClient },
		React.createElement(StorefrontProductPreviewDrawer, {
			productId: "9",
			store: s,
			onClose: () => undefined,
		}),
	);
}

beforeEach(() => {
	mocks.state.calls = 0;
});
afterEach(cleanup);

describe("StorefrontProductPreviewDrawer", () => {
	it("shows unavailable when the product is not found", async () => {
		mocks.state.impl = () =>
			Promise.reject(new ConnectError("missing", Code.NotFound));
		render(drawer(store));
		await screen.findByText("目前無法預覽這項商品");
	});

	it("shows an error with retry when the read fails", async () => {
		mocks.state.impl = () =>
			Promise.reject(new ConnectError("boom", Code.Unavailable));
		render(drawer(store));
		await screen.findByText("productLoadFailed");
		expect(screen.getByText("重新載入")).toBeTruthy();
		expect(screen.queryByText("目前無法預覽這項商品")).toBeNull();
	});

	it("does not refetch when the store object is replaced with the same id", async () => {
		mocks.state.impl = () => Promise.resolve({ id: "9" });
		const view = render(drawer(store));
		await waitFor(() => expect(mocks.state.calls).toBe(1));
		view.rerender(drawer({ ...store }));
		await new Promise((r) => setTimeout(r, 20));
		expect(mocks.state.calls).toBe(1);
	});

	it("shows a renamed store without refetching", async () => {
		mocks.state.impl = () => Promise.resolve({ id: "9" });
		const named = { ...store, name: "Old" } as PublicStoreView;
		const view = render(drawer(named));
		await screen.findByText("Old");
		view.rerender(drawer({ ...named, name: "New" } as PublicStoreView));
		await screen.findByText("New");
		expect(screen.queryByText("Old")).toBeNull();
		expect(mocks.state.calls).toBe(1);
	});
});
