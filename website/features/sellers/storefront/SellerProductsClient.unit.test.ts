import { ProductAvailability } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
/** @vitest-environment jsdom */

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";

const searchProducts = vi.hoisted(() => vi.fn());
vi.mock("@/lib/catalog/public", () => ({ searchProducts }));
vi.mock("@/features/sellers/storefront/StorefrontProductGrid", () => ({
	default: (props: { items: { name: string }[]; footer: React.ReactNode }) =>
		React.createElement(
			"div",
			{ "data-testid": "grid" },
			props.items.map((item) =>
				React.createElement("p", { key: item.name }, item.name),
			),
			props.footer,
		),
}));

import SellerProductsClient from "./SellerProductsClient";

function card(id: string) {
	return {
		id,
		categoryId: "c",
		title: `商品${id}`,
		coverUrl: "",
		minPrice: 100,
		maxPrice: 100,
		availability: ProductAvailability.IN_STOCK,
		salesCount: 0,
		favoriteCount: 0,
		reviewCount: 0,
	};
}

afterEach(() => {
	cleanup();
	window.history.replaceState(null, "", "/");
});

describe("SellerProductsClient", () => {
	it("loads the next segment of this store with the server's token", async () => {
		searchProducts.mockResolvedValueOnce({
			items: [card("2")],
			nextPageToken: "",
		});
		render(
			React.createElement(SellerProductsClient, {
				sellerId: "1001",
				initial: { items: [card("1")], nextPageToken: "t2" },
				unavailable: false,
			}),
			{ wrapper: IntlTestWrapper },
		);
		fireEvent.click(screen.getByRole("button", { name: "載入更多" }));
		expect(await screen.findByText("商品2")).toBeTruthy();
		expect(screen.getByText("商品1")).toBeTruthy();
		expect(searchProducts).toHaveBeenCalledWith(
			{ filter: { storeIds: ["1001"] }, pageSize: 12, pageToken: "t2" },
			expect.anything(),
		);
		expect(screen.queryByRole("button", { name: "載入更多" })).toBeNull();
	});

	it("shows only the failure message when the first segment failed", () => {
		render(
			React.createElement(SellerProductsClient, {
				sellerId: "1001",
				initial: { items: [], nextPageToken: "" },
				unavailable: true,
			}),
			{ wrapper: IntlTestWrapper },
		);
		expect(screen.getByRole("alert")).toBeTruthy();
		expect(screen.queryByTestId("grid")).toBeNull();
	});

	it("offers a way back to the first segment after restoring from the URL", async () => {
		window.history.replaceState(null, "", "/sellers/1001?after=t3");
		searchProducts.mockResolvedValueOnce({
			items: [card("9")],
			nextPageToken: "",
		});
		render(
			React.createElement(SellerProductsClient, {
				sellerId: "1001",
				initial: { items: [card("1")], nextPageToken: "t2" },
				unavailable: false,
			}),
			{ wrapper: IntlTestWrapper },
		);
		expect(await screen.findByText("商品9")).toBeTruthy();
		fireEvent.click(screen.getByRole("button", { name: "從第一件商品看起" }));
		expect(screen.getByText("商品1")).toBeTruthy();
		expect(window.location.search).toBe("");
	});
});
