import { afterEach, beforeEach, describe, expect, it } from "vitest";
import {
	type CheckoutDraft,
	readCheckoutDraft,
	writeCheckoutDraft,
} from "./draft";

function memoryStorage() {
	const store = new Map<string, string>();
	return {
		getItem: (k: string) => store.get(k) ?? null,
		setItem: (k: string, v: string) => {
			store.set(k, v);
		},
		removeItem: (k: string) => {
			store.delete(k);
		},
	};
}

const HOME_DRAFT: CheckoutDraft = {
	version: 2,
	createdAt: 1_757_000_000_000,
	validateAt: 1_757_000_000_000,
	seller: { key: "2685914682", name: "測試賣家" },
	selectedSkuIds: ["101"],
	deliveryTemp: "3202",
	recipient: {
		id: "843856384063471760",
		name: "王小明",
		phone: "0912345678",
		line: "臺北市中正區重慶南路一段1號",
	},
	note: "",
};

beforeEach(() => {
	const g = globalThis as Record<string, unknown>;
	g.window = {
		localStorage: memoryStorage(),
		sessionStorage: memoryStorage(),
	};
});

afterEach(() => {
	delete (globalThis as Record<string, unknown>).window;
});

describe("CheckoutDraft 的逐欄重組", () => {
	it("配送溫層撐過 write → read", () => {
		writeCheckoutDraft(HOME_DRAFT);

		expect(readCheckoutDraft()?.deliveryTemp).toEqual(HOME_DRAFT.deliveryTemp);
	});

	it("收件地址 id 撐得過去", () => {
		writeCheckoutDraft(HOME_DRAFT);

		expect(String(readCheckoutDraft()?.recipient?.id)).toBe(
			"843856384063471760",
		);
	});
});
