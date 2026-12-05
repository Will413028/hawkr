// @vitest-environment jsdom

import { cleanup, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const state = vi.hoisted(() => ({ coupons: [] as unknown[] }));

vi.mock("@tanstack/react-query", () => ({
	keepPreviousData: Symbol("keepPreviousData"),
	useQuery: () => ({ data: state.coupons, error: null, isLoading: false }),
}));
vi.mock("@/components/shared/Avatar", () => ({ default: () => null }));
vi.mock("@/components/shared/Link", () => ({
	default: ({ children, href }: { children: React.ReactNode; href: string }) =>
		React.createElement("a", { href }, children),
}));
vi.mock("@/components/shared/ScPrimitives", () => ({
	ScPill: ({ children }: { children: React.ReactNode }) =>
		React.createElement("span", null, children),
}));
vi.mock("@/components/shared/SellerPageShell", () => ({
	SellerPageShell: ({ children }: { children: React.ReactNode }) =>
		React.createElement("main", null, children),
}));
vi.mock("@/features/account/components/AccountEmptyIcon", () => ({
	AccountEmptyStateIcon: () => null,
}));
vi.mock("@/lib/auth/account-query", () => ({
	accountQueryFn: (_status: unknown, fn: () => unknown) => fn,
	accountQueryPending: () => false,
}));
vi.mock("@/lib/auth/use-account-status", () => ({
	useAccountStatus: () => "signedIn",
}));
vi.mock("@/lib/hooks/useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "buyer-1" }),
}));
vi.mock("@/lib/seller/useStoreCardViews", () => ({
	useStoreCardViews: (ids: string[]) => ({
		views: new Map(ids.map((id) => [id, { href: `/sellers/${id}` }])),
		settled: true,
	}),
}));

import { commonStoreCardClosedStore } from "@hawkr/ui-text/keys";
import { uiTextFor } from "@/lib/i18n/ui-text";
import { defaultLocale } from "@/lib/intl/config";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import CouponsClient from "./CouponsClient";

const closedStore = uiTextFor(defaultLocale)(commonStoreCardClosedStore());

function showCoupon(coupon: unknown) {
	state.coupons = [coupon];
	return render(
		React.createElement(
			IntlTestWrapper,
			null,
			React.createElement(CouponsClient),
		),
	);
}

beforeEach(() => {
	state.coupons = [];
});

afterEach(cleanup);

describe("CouponsClient store labels", () => {
	it("store-scoped coupon without a name shows the closed-store label", () => {
		showCoupon({
			id: "voucher-store",
			name: "Store coupon",
			type: "amount",
			kind: "cash",
			value: 50,
			status: "unused",
			hasStore: true,
			applicableStoreId: "store-1",
		});

		expect(screen.getByText(closedStore)).toBeTruthy();
		expect(
			screen.getByText(closedStore).closest("a")?.getAttribute("href"),
		).toBe("/sellers/store-1");
		expect(screen.queryByText("Hawkr · 全平台券")).toBeNull();
	});

	it("platform coupon shows the platform label", () => {
		showCoupon({
			id: "voucher-platform",
			name: "Platform coupon",
			type: "amount",
			kind: "cash",
			value: 50,
			status: "unused",
			hasStore: false,
		});

		expect(screen.getByText("Hawkr · 全平台券")).toBeTruthy();
		expect(screen.queryByText(closedStore)).toBeNull();
	});
});
