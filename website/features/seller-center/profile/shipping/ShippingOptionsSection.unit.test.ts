// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import {
	ShippingOptionSchema,
	ShippingProfileSchema,
	ShippingRateSchema,
	ShippingZoneSchema,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const repo = vi.hoisted(() => ({
	list: vi.fn(),
	listOptions: vi.fn(),
	createOption: vi.fn(),
	updateOption: vi.fn(),
	removeOption: vi.fn(),
}));

vi.mock("@/lib/seller-data/scope", () => ({
	useShippingProfileRepo: () => repo,
}));
vi.mock("@/lib/hooks/useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "seller-1", activeRole: null }),
}));
vi.mock("@/lib/i18n/ui-text", () => ({
	useDefaultErrorText: () => () => "default-error",
}));
vi.mock("@hawkr/api/connect/submit", async (importActual) => ({
	...(await importActual<typeof import("@hawkr/api/connect/submit")>()),
	submitError: (err: unknown) =>
		err instanceof Error && err.message === "conflict"
			? { kind: "conflict", metadata: {} }
			: { kind: "message", message: "boom" },
}));

import messages from "@/messages/zh-TW.json";
import ShippingOptionsSection from "./ShippingOptionsSection";

function option(optionId: string, name: string, etag: string, zoneCount = 0) {
	return create(ShippingOptionSchema, { optionId, name, etag, zoneCount });
}

function profile(zones: { name: string; options: string[] }[]) {
	return create(ShippingProfileSchema, {
		profileId: "p1",
		name: "一般",
		zones: zones.map((z) =>
			create(ShippingZoneSchema, {
				name: z.name,
				rates: z.options.map((optionId) =>
					create(ShippingRateSchema, { optionId }),
				),
			}),
		),
	});
}

function mount() {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false, gcTime: Infinity } },
	});
	return render(
		React.createElement(
			QueryClientProvider,
			{ client },
			React.createElement(
				NextIntlClientProvider,
				{ locale: "zh-TW", messages, timeZone: "Asia/Taipei", children: null },
				React.createElement(ShippingOptionsSection),
			),
		),
	);
}

beforeEach(() => {
	vi.clearAllMocks();
	repo.list.mockResolvedValue([]);
});
afterEach(cleanup);

describe("ShippingOptionsSection", () => {
	it("retries a rename with the latest etag after a version conflict", async () => {
		repo.listOptions
			.mockResolvedValueOnce([
				option("1", "標準運費", "1"),
				option("2", "快遞", "1"),
			])
			.mockResolvedValue([
				option("1", "標準運費", "2"),
				option("2", "快遞", "1"),
			]);
		repo.updateOption
			.mockRejectedValueOnce(new Error("conflict"))
			.mockResolvedValueOnce(option("1", "新名稱", "3"));
		mount();
		await screen.findByText("標準運費");
		fireEvent.click(
			screen.getAllByRole("button", { name: "編輯" })[0] as HTMLElement,
		);
		fireEvent.change(await screen.findByLabelText("選項名稱"), {
			target: { value: "新名稱" },
		});
		fireEvent.click(screen.getByRole("button", { name: "儲存" }));
		await screen.findByText(
			messages.sellerShippingProfiles.options.versionConflict,
		);
		expect(repo.updateOption).toHaveBeenLastCalledWith({
			optionId: "1",
			name: "新名稱",
			etag: "1",
		});
		fireEvent.click(screen.getByRole("button", { name: "儲存" }));
		await waitFor(() => expect(repo.updateOption).toHaveBeenCalledTimes(2));
		expect(repo.updateOption).toHaveBeenLastCalledWith({
			optionId: "1",
			name: "新名稱",
			etag: "2",
		});
	});

	it("closes the dialog and says so when the option vanished during a conflict", async () => {
		repo.listOptions
			.mockResolvedValueOnce([
				option("1", "標準運費", "1"),
				option("2", "快遞", "1"),
			])
			.mockResolvedValue([option("1", "標準運費", "1")]);
		repo.removeOption.mockRejectedValueOnce(new Error("conflict"));
		mount();
		await screen.findByText("快遞");
		fireEvent.click(
			screen.getAllByRole("button", { name: "刪除" })[1] as HTMLElement,
		);
		await waitFor(() =>
			expect(screen.getAllByRole("button", { name: "刪除" }).length).toBe(3),
		);
		fireEvent.click(
			screen.getAllByRole("button", { name: "刪除" }).at(-1) as HTMLElement,
		);
		await screen.findByText(messages.sellerShippingProfiles.options.gone);
		expect(screen.queryByText("快遞")).toBeNull();
	});

	it("lists the zones whose rate goes away with the option", async () => {
		repo.listOptions.mockResolvedValue([
			option("1", "標準運費", "1", 2),
			option("2", "快遞", "1", 1),
		]);
		repo.list.mockResolvedValue([
			profile([
				{ name: "台灣", options: ["1", "2"] },
				{ name: "離島", options: ["2"] },
			]),
		]);
		mount();
		await screen.findByText("快遞");
		await waitFor(() => expect(repo.list).toHaveBeenCalled());
		fireEvent.click(
			screen.getAllByRole("button", { name: "刪除" })[0] as HTMLElement,
		);
		await screen.findByText(
			messages.sellerShippingProfiles.options.removeBodyWithZones,
		);
		expect(screen.getByText("一般 台灣")).toBeTruthy();
		expect(screen.queryByText("一般 離島")).toBeNull();
		expect(
			screen.getAllByRole("button", { name: "刪除" }).length,
		).toBeGreaterThan(1);
	});

	it("refuses to delete an option that would leave a zone empty and lists those zones", async () => {
		repo.listOptions.mockResolvedValue([
			option("1", "標準運費", "1", 2),
			option("2", "快遞", "1", 1),
		]);
		repo.list.mockResolvedValue([
			profile([
				{ name: "台灣", options: ["1", "2"] },
				{ name: "離島", options: ["2"] },
			]),
		]);
		mount();
		await screen.findByText("快遞");
		await waitFor(() => expect(repo.list).toHaveBeenCalled());
		fireEvent.click(
			screen.getAllByRole("button", { name: "刪除" })[1] as HTMLElement,
		);
		await screen.findByText(
			messages.sellerShippingProfiles.options.removeBlocked,
		);
		expect(screen.getByText("一般 離島")).toBeTruthy();
		expect(screen.queryByText("一般 台灣")).toBeNull();
		expect(screen.getAllByRole("button", { name: "刪除" })).toHaveLength(2);
		expect(
			screen.getAllByRole("button", { name: "關閉" }).length,
		).toBeGreaterThan(0);
		expect(repo.removeOption).not.toHaveBeenCalled();
	});
});
