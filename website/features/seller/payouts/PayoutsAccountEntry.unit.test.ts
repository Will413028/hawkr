// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import {
	PayoutStoreSchema,
	StoreStatus,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { cleanup, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import PayoutsAccountEntry from "./PayoutsAccountEntry";

const state = vi.hoisted(() => ({ stores: null as unknown }));

vi.mock("@/lib/hooks/useSellerEarnings", () => ({
	usePayoutStores: () => ({ stores: state.stores }),
}));
vi.mock("@/components/shared/Link", () => ({
	default: ({ href, children }: { href: string; children: React.ReactNode }) =>
		React.createElement("a", { href }, children),
}));

afterEach(() => {
	cleanup();
});

const store = (status: StoreStatus) =>
	create(PayoutStoreSchema, { storeId: String(status), status });

describe("帳號頁的「查看收入」", () => {
	it.each([
		["已關閉的店", [store(StoreStatus.CLOSED)], true],
		["關閉中的店", [store(StoreStatus.CLOSING)], true],
		["有營業中的店", [store(StoreStatus.ACTIVE)], false],
		[
			"有營業中與已關閉的店",
			[store(StoreStatus.ACTIVE), store(StoreStatus.CLOSED)],
			false,
		],
		["沒有店", [], false],
		["還沒讀到", null, false],
	])("%s", (_name, stores, shown) => {
		state.stores = stores;
		render(React.createElement(PayoutsAccountEntry), {
			wrapper: IntlTestWrapper,
		});
		const link = screen.queryByRole("link", { name: "查看收入" });
		expect(link?.getAttribute("href") ?? null).toBe(
			shown ? "/seller-center/earnings" : null,
		);
	});
});
