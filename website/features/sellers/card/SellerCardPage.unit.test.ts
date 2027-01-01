import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

const storeProducts = vi.hoisted(() => vi.fn(async () => null as unknown));
vi.mock("@/lib/api/cached", () => ({
	getCachedStoreProducts: storeProducts,
}));
vi.mock("@/components/shared/AppIcon", () => ({ default: () => null }));
vi.mock("@/components/shared/Avatar", () => ({ default: () => null }));
vi.mock("@/components/shared/BrandLogo", () => ({ default: () => null }));
vi.mock("@/components/shared/Link", () => ({
	default: ({ href, children }: { href: string; children: unknown }) =>
		createElement("a", { href }, children as never),
}));
vi.mock("@/features/seller/components/SellerCoverMedia", () => ({
	default: () => null,
}));
vi.mock("./SellerCardProductRail", () => ({
	default: (props: { status: string; products: unknown[] }) =>
		createElement("i", {
			"data-status": props.status,
			"data-count": props.products.length,
		}),
}));

import SellerCardPage from "./SellerCardPage";

async function html(seller: Record<string, unknown>): Promise<string> {
	return renderToStaticMarkup(
		await SellerCardPage({
			seller: { name: "店", storeCode: "2662192214", ...seller },
			locale: "zh-TW",
		}),
	);
}

describe("SellerCardPage stats", () => {
	it("renders an em dash review count when reviewCount is unset", async () => {
		const out = await html({ ratingAverage: 4.5 });
		expect(out).toContain("4.5");
		expect(out).toContain("— 則評價");
	});

	it("shows the review count when it is set", async () => {
		const out = await html({ ratingAverage: 4.5, reviewCount: 12 });
		expect(out).toContain("12 則評價");
	});

	it("links the storefront by store_code", async () => {
		expect(await html({})).toContain('href="/sellers/2662192214"');
	});
});

describe("SellerCardPage products", () => {
	const card = {
		id: "p1",
		categoryId: "c",
		title: "米",
		coverUrl: "",
		minPrice: 100,
		maxPrice: 100,
		available: true,
		salesCount: 0,
		favoriteCount: 0,
		reviewCount: 0,
	};

	it("reads the store's products by store id and shows them", async () => {
		storeProducts.mockResolvedValueOnce({ items: [card], nextPageToken: "" });
		const out = await html({ storeId: "1001" });
		expect(storeProducts).toHaveBeenLastCalledWith("1001", 8, "zh-TW");
		expect(out).toContain('data-status="loaded"');
		expect(out).toContain('data-count="1"');
	});

	it("treats the store id as an opaque string", async () => {
		const storeId = "01920000-0000-7000-8000-000000000001";
		storeProducts.mockResolvedValueOnce({ items: [card], nextPageToken: "" });
		await html({ storeId });
		expect(storeProducts).toHaveBeenLastCalledWith(storeId, 8, "zh-TW");
	});

	it("is empty when the store has no products and unavailable when the read fails", async () => {
		storeProducts.mockResolvedValueOnce({ items: [], nextPageToken: "" });
		expect(await html({ storeId: "1001" })).toContain('data-status="empty"');
		storeProducts.mockRejectedValueOnce(new Error("down"));
		expect(await html({ storeId: "1001" })).toContain(
			'data-status="unavailable"',
		);
	});
});
