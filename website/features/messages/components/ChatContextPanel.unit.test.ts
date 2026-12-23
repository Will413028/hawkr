/** @vitest-environment jsdom */

import { create } from "@bufbuild/protobuf";
import {
	StoreCardSchema,
	StoreCardStatus,
} from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { type AppLocale, messagesFor } from "@/lib/intl/config";

const mocks = vi.hoisted(() => ({ cards: new Map<string, unknown>() }));

vi.mock("@/lib/seller/fetchStoreCards", async (importOriginal) => ({
	...(await importOriginal<typeof import("@/lib/seller/fetchStoreCards")>()),
	fetchStoreCards: vi.fn(async () => mocks.cards),
}));
vi.mock("@/components/shared/Link", () => ({
	default: ({
		href,
		children,
		className,
	}: {
		href: string;
		children: React.ReactNode;
		className?: string;
	}) => React.createElement("a", { href, className }, children),
}));
const searchProducts = vi.hoisted(() =>
	vi.fn(async () => ({ items: [] as unknown[], nextPageToken: "" })),
);
vi.mock("@/lib/catalog/public", () => ({ searchProducts }));

import ChatContextPanel from "./ChatContextPanel";

function renderPanel(
	status: StoreCardStatus,
	locale: AppLocale = "zh-TW",
	over: Record<string, unknown> = {},
) {
	mocks.cards = new Map([
		[
			"7",
			create(StoreCardSchema, {
				id: "7",
				storeCode: "shop7",
				name: "小店",
				status,
				...over,
			}),
		],
	]);
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	const tree = React.createElement(
		QueryClientProvider,
		{ client },
		React.createElement(ChatContextPanel, { sellerId: "7" }),
	);
	return render(
		React.createElement(NextIntlClientProvider, {
			locale,
			messages: messagesFor(locale),
			children: tree,
		}),
	);
}

afterEach(cleanup);

describe("ChatContextPanel store states (B11)", () => {
	it("links an open store", async () => {
		renderPanel(StoreCardStatus.OPEN);
		const link = await screen.findByRole("link", { name: "前往賣場" });
		expect(link.getAttribute("href")).toBe("/sellers/shop7");
	});

	it("shows 暫停營業 without a link for a paused store", async () => {
		renderPanel(StoreCardStatus.PAUSED);
		expect(await screen.findByText("暫停營業")).toBeTruthy();
		expect(screen.queryByRole("link", { name: "前往賣場" })).toBeNull();
	});

	it("shows 已關閉 without a link for a closed store", async () => {
		renderPanel(StoreCardStatus.CLOSED);
		expect(await screen.findByText("已關閉")).toBeTruthy();
		expect(screen.queryByRole("link", { name: "前往賣場" })).toBeNull();
	});

	it("names a closed store without a name 已關閉的店家, in English too", async () => {
		renderPanel(StoreCardStatus.CLOSED, "zh-TW", { name: undefined });
		expect(await screen.findByText("已關閉的店家")).toBeTruthy();
		cleanup();
		renderPanel(StoreCardStatus.PAUSED, "en");
		expect(await screen.findByText("Temporarily closed")).toBeTruthy();
	});
});

describe("ChatContextPanel products", () => {
	it("lists the store's products by store id", async () => {
		searchProducts.mockResolvedValueOnce({
			items: [
				{
					id: "p1",
					categoryId: "c",
					title: "高山茶",
					coverUrl: "https://img/p1",
					minPrice: 300,
					maxPrice: 300,
					available: true,
					salesCount: 0,
					favoriteCount: 0,
					reviewCount: 0,
				},
			],
			nextPageToken: "",
		});
		renderPanel(StoreCardStatus.OPEN);
		expect(await screen.findByText("高山茶")).toBeTruthy();
		expect(screen.getByText("NT$ 300")).toBeTruthy();
		expect(searchProducts).toHaveBeenCalledWith(
			{ filter: { storeIds: ["7"] }, pageSize: 3 },
			expect.anything(),
		);
	});
});

describe("ChatContextPanel seller switch", () => {
	it("drops the previous seller's products when the next seller's fetch fails", async () => {
		mocks.cards = new Map(
			["7", "8"].map((id) => [
				id,
				create(StoreCardSchema, {
					id,
					storeCode: `shop${id}`,
					name: `店${id}`,
					status: StoreCardStatus.OPEN,
				}),
			]),
		);
		searchProducts
			.mockResolvedValueOnce({
				items: [
					{
						id: "p1",
						categoryId: "c",
						title: "高山茶",
						coverUrl: "https://img/p1",
						minPrice: 300,
						maxPrice: 300,
						available: true,
						salesCount: 0,
						favoriteCount: 0,
						reviewCount: 0,
					},
				],
				nextPageToken: "",
			})
			.mockRejectedValueOnce(new Error("down"));
		const client = new QueryClient({
			defaultOptions: { queries: { retry: false } },
		});
		const tree = (sellerId: string) =>
			React.createElement(NextIntlClientProvider, {
				locale: "zh-TW",
				messages: messagesFor("zh-TW"),
				children: React.createElement(
					QueryClientProvider,
					{ client },
					React.createElement(ChatContextPanel, { sellerId }),
				),
			});
		const view = render(tree("7"));
		expect(await screen.findByText("高山茶")).toBeTruthy();
		view.rerender(tree("8"));
		await screen.findByText("店8");
		expect(screen.queryByText("高山茶")).toBeNull();
	});
});
