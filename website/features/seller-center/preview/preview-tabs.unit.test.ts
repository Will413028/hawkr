import { create } from "@bufbuild/protobuf";
import {
	ProductStatus,
	SellerProductSummarySchema,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import * as React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { PublicStoreView } from "@/lib/seller/public-store";
import {
	PREVIEW_MESSAGES_UNAVAILABLE,
	PREVIEW_REVIEWS_UNAVAILABLE,
} from "@/lib/seller/storefront-preview";

const mocks = vi.hoisted(() => ({
	useMyProducts: vi.fn(),
	gridProps: vi.fn(),
	messageTab: vi.fn(),
	reviewsFetch: vi.fn(),
	statsFetch: vi.fn(),
	queryState: { data: undefined as unknown, isError: false },
}));

vi.mock("@/lib/hooks/useSellerProducts", () => ({
	useMyProducts: mocks.useMyProducts,
}));
vi.mock("next-intl", () => ({
	useTranslations: () => (key: string) => key,
}));
vi.mock("@/features/sellers/storefront/StorefrontProductGrid", () => ({
	default: (props: Record<string, unknown>) => {
		mocks.gridProps(props);
		return null;
	},
}));
vi.mock("@/features/sellers/components/SellerMessageTab", () => ({
	default: () => {
		mocks.messageTab();
		return null;
	},
}));
vi.mock("@/lib/reviews/repo", () => ({
	fetchStoreReviewsPage: mocks.reviewsFetch,
	fetchStoreReviewStats: mocks.statsFetch,
	STORE_REVIEWS_PAGE_SIZE: 10,
}));
vi.mock("@/features/sellers/reviews/ReviewsClient", () => ({
	default: () => null,
}));
vi.mock("@tanstack/react-query", () => ({
	useQuery: (options: { queryFn: () => unknown }) => {
		void options.queryFn();
		return { ...mocks.queryState };
	},
	useInfiniteQuery: () => ({ data: undefined, isError: false }),
}));

import { twd } from "@/tests/helpers/money";
import PreviewMessagesTab from "./PreviewMessagesTab";
import PreviewProductsTab from "./PreviewProductsTab";
import PreviewReviewsTab from "./PreviewReviewsTab";
import { PreviewStoreProvider } from "./PreviewStoreContext";

const view: PublicStoreView = {
	storeId: "700",
	storeCode: "123456",
	name: "預覽店",
	description: "",
	prize: "",
	websiteUrl: "",
	logo_url: "",
	coverImage: "",
	city: "",
	district: "",
};

function renderTab(
	tab: () => React.ReactElement | null,
	canBePublic: boolean,
): string {
	return renderToStaticMarkup(
		React.createElement(
			PreviewStoreProvider,
			{ value: { view, canBePublic } },
			React.createElement(tab),
		),
	);
}

beforeEach(() => {
	mocks.queryState = { data: undefined, isError: false };
	for (const mock of Object.values(mocks)) {
		if (typeof mock === "function") mock.mockReset();
	}
});

describe("preview reviews and messages tabs when the store cannot be public", () => {
	it("shows the reviews copy and makes no public reads", () => {
		const html = renderTab(PreviewReviewsTab, false);
		expect(html).toContain(PREVIEW_REVIEWS_UNAVAILABLE);
		expect(html).toContain("店家公開後，買家的評價會顯示在這裡。");
		expect(mocks.reviewsFetch).not.toHaveBeenCalled();
		expect(mocks.statsFetch).not.toHaveBeenCalled();
	});

	it("shows the messages copy and never mounts the forum", () => {
		const html = renderTab(PreviewMessagesTab, false);
		expect(html).toContain(PREVIEW_MESSAGES_UNAVAILABLE);
		expect(html).toContain("店家公開後，買家的迴響會顯示在這裡。");
		expect(mocks.messageTab).not.toHaveBeenCalled();
	});

	it("reads the public sources once the store can be public", () => {
		renderTab(PreviewReviewsTab, true);
		expect(mocks.reviewsFetch).toHaveBeenCalledWith("700");
		expect(mocks.statsFetch).toHaveBeenCalledWith("700");

		const html = renderTab(PreviewMessagesTab, true);
		expect(mocks.messageTab).toHaveBeenCalledTimes(1);
		expect(html).not.toContain(PREVIEW_MESSAGES_UNAVAILABLE);
	});
});

describe("preview reviews tab outage", () => {
	it("renders the error state instead of an empty list when the read fails", () => {
		mocks.queryState = { data: undefined, isError: true };
		const html = renderTab(PreviewReviewsTab, true);
		expect(html).toContain("評價暫時載入不到，請稍後再試。");
	});
});

describe("preview products tab", () => {
	function listResult(overrides: Record<string, unknown> = {}) {
		return {
			products: [
				create(SellerProductSummarySchema, {
					id: "1",
					title: "商品1",
					minPrice: twd(100),
					maxPrice: twd(100),
					totalStock: 3,
				}),
				create(SellerProductSummarySchema, {
					id: "2",
					title: "商品2",
					minPrice: twd(200),
					maxPrice: twd(200),
					totalStock: 0,
				}),
			],
			loading: false,
			loadingMore: false,
			hasMore: false,
			error: null,
			loadMore: vi.fn(),
			refresh: vi.fn(),
			...overrides,
		};
	}

	it("asks only for ACTIVE products so drafts never reach the grid", () => {
		mocks.useMyProducts.mockReturnValue(listResult());
		renderTab(PreviewProductsTab, true);

		expect(mocks.useMyProducts).toHaveBeenCalledWith(
			{ status: ProductStatus.ACTIVE },
			expect.objectContaining({ pageSize: 12 }),
		);
		const props = mocks.gridProps.mock.calls[0][0] as {
			items: Array<{ id: string }>;
			cardPreview: boolean;
		};
		expect(props.items.map((item) => item.id)).toEqual(["1", "2"]);
		expect(props.cardPreview).toBe(true);
	});

	it("shows load more only while the server has another page", () => {
		mocks.useMyProducts.mockReturnValue(listResult({ hasMore: false }));
		renderTab(PreviewProductsTab, true);
		const footerOff = mocks.gridProps.mock.calls[0][0] as {
			footer: React.ReactElement;
		};
		expect(renderToStaticMarkup(footerOff.footer)).not.toContain("loadMore");

		mocks.gridProps.mockReset();
		mocks.useMyProducts.mockReturnValue(listResult({ hasMore: true }));
		renderTab(PreviewProductsTab, true);
		const footerOn = mocks.gridProps.mock.calls[0][0] as {
			footer: React.ReactElement;
		};
		expect(renderToStaticMarkup(footerOn.footer)).toContain("loadMore");
	});

	it("shows only the error state, not an empty grid, when the first page fails", () => {
		mocks.useMyProducts.mockReturnValue(
			listResult({ products: [], error: new Error("down") }),
		);
		const html = renderTab(PreviewProductsTab, true);
		expect(html).toContain("unavailable");
		expect(mocks.gridProps).not.toHaveBeenCalled();
	});

	it("keeps the loaded cards and shows the error when a later page fails", () => {
		mocks.useMyProducts.mockReturnValue(
			listResult({ hasMore: true, error: new Error("down") }),
		);
		renderTab(PreviewProductsTab, true);
		const props = mocks.gridProps.mock.calls[0][0] as {
			items: unknown[];
			footer: React.ReactElement;
		};
		expect(props.items).toHaveLength(2);
		expect(renderToStaticMarkup(props.footer)).toContain("unavailable");
	});
});
