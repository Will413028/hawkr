/** @vitest-environment jsdom */

import {
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Address } from "@/lib/addresses/repo";
import messages from "@/messages/zh-TW.json";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import AddressesClient from "./AddressesClient";
import AddressFormClient from "./AddressFormClient";

const mocks = vi.hoisted(() => ({
	addresses: [] as unknown[],
	enabledRegionCodes: [] as string[],
	search: new URLSearchParams(),
	create: vi.fn(async () => {}),
	update: vi.fn(async () => {}),
}));

vi.mock("@/lib/hooks/useAddresses", () => ({
	useAddresses: () => ({
		addresses: mocks.addresses,
		defaultAddress: mocks.addresses[0] ?? null,
		enabledRegionCodes: mocks.enabledRegionCodes,
		loading: false,
		error: null,
		create: mocks.create,
		update: mocks.update,
		remove: vi.fn(),
		setDefault: vi.fn(),
	}),
}));
vi.mock("next/navigation", () => ({ useSearchParams: () => mocks.search }));
vi.mock("@/lib/navigation/use-observed-router", () => ({
	useObservedRouter: () => ({ push: vi.fn() }),
}));
vi.mock("@/lib/feedback/action-toast", () => ({ toastActionResult: vi.fn() }));
vi.mock("@/components/shared/BackLink", () => ({ BackLink: () => null }));
vi.mock("@/components/shared/SellerPageShell", () => ({
	SellerPageShell: ({ children }: { children: React.ReactNode }) => children,
}));
vi.mock("@/components/shared/AppIcon", () => ({ default: () => null }));
vi.mock("@/features/cart/components/CartSheetPortal", () => ({
	CartSheetPortal: ({ children }: { children: React.ReactNode }) => children,
}));
vi.mock("@/components/ui", async () => await import("@/tests/mocks/ui-fields"));
vi.mock("@/components/ui/Button", () => ({
	default: ({
		children,
		type,
		onClick,
		href,
	}: {
		children: React.ReactNode;
		type?: "submit" | "button";
		onClick?: () => void;
		href?: string;
	}) =>
		href
			? React.createElement("a", { href }, children)
			: React.createElement(
					"button",
					{ type: type ?? "button", onClick },
					children,
				),
	buttonClasses: () => "",
}));

const TW: Address = {
	id: "1",
	etag: "v1",
	receiverName: "王小明",
	receiverPhone: "0912345678",
	regionCode: "TW",
	postalCode: "100",
	administrativeArea: "63000",
	locality: "63000050",
	addressLines: ["重慶南路一段 1 號"],
	isDefault: true,
};

const JP: Address = {
	id: "2",
	etag: "v2",
	receiverName: "佐藤",
	receiverPhone: "+81 90 1234 5678",
	regionCode: "JP",
	postalCode: "100-0001",
	administrativeArea: "東京都",
	locality: "千代田区",
	addressLines: ["千代田 1-1"],
	isDefault: true,
};

const JP_TEXT = "千代田 1-1, 千代田区, 東京都, 100-0001, 日本";

beforeEach(() => {
	mocks.addresses = [];
	mocks.enabledRegionCodes = ["TW"];
	mocks.search = new URLSearchParams();
	mocks.create.mockClear();
	mocks.update.mockClear();
});
afterEach(cleanup);

const type = (label: string, value: string) =>
	fireEvent.change(screen.getByLabelText(label), { target: { value } });

function fillJapan() {
	type("收件人姓名", "佐藤");
	type("聯絡電話", " +81 90 1234 5678 ");
	type("州／省／行政區", "東京都");
	type("城市", "千代田区");
	type("郵遞區號", "100-0001");
	type("詳細地址", "千代田 1-1");
}

function fillTaiwan() {
	type("收件人姓名", "王小明");
	type("聯絡電話", "0912-345-678");
	type("縣市", "63000");
	type("鄉鎮市區", "63000050");
	type("詳細地址", "重慶南路一段 1 號");
}

const JP_BODY = {
	receiverName: "佐藤",
	receiverPhone: "+81 90 1234 5678",
	regionCode: "JP",
	administrativeArea: "東京都",
	locality: "千代田区",
	postalCode: "100-0001",
	addressLines: ["千代田 1-1"],
	isDefault: false,
};

const TW_BODY = {
	receiverName: "王小明",
	receiverPhone: "0912345678",
	regionCode: "TW",
	administrativeArea: "63000",
	locality: "63000050",
	postalCode: "",
	addressLines: ["重慶南路一段 1 號"],
	isDefault: false,
};

const save = () =>
	fireEvent.click(screen.getByRole("button", { name: "儲存地址" }));

const mountPage = (mode: "create" | "edit", initialId?: string) =>
	render(React.createElement(AddressFormClient, { mode, initialId }), {
		wrapper: IntlTestWrapper,
	});

const mountList = () =>
	render(React.createElement(AddressesClient), { wrapper: IntlTestWrapper });

describe("address page by country", () => {
	it.each([
		["TW", fillTaiwan, TW_BODY],
		["JP", fillJapan, JP_BODY],
	])("creates a %s address", async (region, fill, body) => {
		mocks.enabledRegionCodes = [region];
		mountPage("create");
		expect(screen.queryByLabelText("國家或地區")).toBeNull();
		fill();
		save();
		await waitFor(() => expect(mocks.create).toHaveBeenCalledWith(body));
	});

	it("keeps the country of an edited address that is not enabled", async () => {
		mocks.addresses = [JP];
		mountPage("edit", "2");
		type("詳細地址", "千代田 2-2");
		save();
		await waitFor(() =>
			expect(mocks.update).toHaveBeenCalledWith("2", "v2", {
				receiverName: "佐藤",
				receiverPhone: "+81 90 1234 5678",
				isDefault: true,
				address: {
					regionCode: "JP",
					administrativeArea: "東京都",
					locality: "千代田区",
					postalCode: "100-0001",
					addressLines: ["千代田 2-2"],
				},
			}),
		);
	});

	it.each([
		["TW", TW],
		["JP", JP],
	])("saves an unchanged %s address without its area", async (_, address) => {
		mocks.addresses = [address];
		mountPage("edit", address.id);
		save();
		await waitFor(() =>
			expect(mocks.update).toHaveBeenCalledWith(address.id, address.etag, {
				receiverName: address.receiverName,
				receiverPhone: address.receiverPhone,
				isDefault: true,
			}),
		);
	});

	it("moves a new address to an enabled country once the list arrives", () => {
		mocks.enabledRegionCodes = [];
		const view = mountPage("create");
		expect(screen.getByLabelText("縣市")).toBeTruthy();
		mocks.enabledRegionCodes = ["JP"];
		view.rerender(React.createElement(AddressFormClient, { mode: "create" }));
		expect(screen.getByLabelText("城市")).toBeTruthy();
	});

	it("ignores a linked country that is not enabled", () => {
		mocks.search = new URLSearchParams({
			region: "JP",
			county: "東京都",
			town: "千代田区",
		});
		mountPage("create");
		expect(screen.queryByLabelText("城市")).toBeNull();
		const county = screen.getByLabelText("縣市") as HTMLSelectElement;
		expect(county.value).toBe("");
		expect(county.disabled).toBe(false);
	});

	it("drops the linked country once the list shows it is not enabled", () => {
		mocks.enabledRegionCodes = [];
		mocks.search = new URLSearchParams({
			region: "JP",
			county: "東京都",
			town: "千代田区",
		});
		const view = mountPage("create");
		expect(screen.getByLabelText("城市")).toHaveProperty("disabled", true);
		mocks.enabledRegionCodes = ["TW"];
		view.rerender(React.createElement(AddressFormClient, { mode: "create" }));
		expect(screen.queryByLabelText("城市")).toBeNull();
		expect(screen.getByLabelText("縣市")).toHaveProperty("disabled", false);
		expect(screen.getByLabelText("縣市")).toHaveProperty("value", "");
	});

	it("checks a touched phone again when the country changes", async () => {
		mocks.addresses = [JP];
		mountPage("edit", "2");
		fireEvent.blur(screen.getByLabelText("聯絡電話"));
		type("國家或地區", "TW");
		expect(
			await screen.findByText(messages.errors.account.mobileInvalid),
		).toBeTruthy();
	});

	it("starts from the country and area named in the link", () => {
		mocks.enabledRegionCodes = ["TW", "JP"];
		mocks.search = new URLSearchParams({
			region: "JP",
			county: "東京都",
			town: "千代田区",
		});
		mountPage("create");
		const city = screen.getByLabelText("城市") as HTMLInputElement;
		expect(city.value).toBe("千代田区");
		expect(city.disabled).toBe(true);
	});
});

describe("address list by country", () => {
	it.each([
		["TW", TW, "臺北市中正區重慶南路一段 1 號"],
		["JP", JP, JP_TEXT],
	])("shows a %s address", (_, address, text) => {
		mocks.addresses = [address];
		mountList();
		expect(screen.getByText(text)).toBeTruthy();
	});

	it.each([
		["TW", fillTaiwan, TW_BODY],
		["JP", fillJapan, JP_BODY],
	])("creates a %s address from the sheet", async (region, fill, body) => {
		mocks.enabledRegionCodes = [region];
		mountList();
		fireEvent.click(screen.getByRole("button", { name: "管理宅配地址" }));
		fireEvent.click(screen.getByRole("button", { name: "＋ 新增宅配地址" }));
		fill();
		save();
		await waitFor(() => expect(mocks.create).toHaveBeenCalledWith(body));
	});

	it("checks a touched phone again when the sheet changes country", async () => {
		mocks.addresses = [JP];
		mountList();
		fireEvent.click(screen.getByRole("button", { name: "編輯" }));
		fireEvent.blur(screen.getByLabelText("聯絡電話"));
		type("國家或地區", "TW");
		expect(
			await screen.findByText(messages.errors.account.mobileInvalid),
		).toBeTruthy();
	});

	it("keeps the country when the sheet edits an address that is not enabled", async () => {
		mocks.addresses = [JP];
		mountList();
		fireEvent.click(screen.getByRole("button", { name: "編輯" }));
		type("詳細地址", "千代田 2-2");
		fireEvent.click(screen.getByRole("button", { name: "更新地址" }));
		await waitFor(() =>
			expect(mocks.update).toHaveBeenCalledWith(
				"2",
				"v2",
				expect.objectContaining({
					address: expect.objectContaining({ regionCode: "JP" }),
				}),
			),
		);
	});
});
