// @vitest-environment jsdom

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook } from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({ fetchAvailableCoupons: vi.fn() }));

vi.mock("@/lib/auth/use-account-status", () => ({
	useAccountStatus: () => "signedIn",
}));
vi.mock("@/lib/i18n/ui-text", () => ({ useDefaultErrorText: () => ({}) }));
vi.mock("@/lib/coupons/repo", () => ({
	fetchAvailableCoupons: mocks.fetchAvailableCoupons,
}));
vi.mock("./useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "buyer-1", activeRole: null }),
}));

import { useCartCoupons } from "./useCartCoupons";

afterEach(() => {
	cleanup();
	vi.useRealTimers();
	vi.clearAllMocks();
});

function queryWrapper() {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false, gcTime: Infinity } },
	});
	return function Wrapper({ children }: { children: React.ReactNode }) {
		return React.createElement(QueryClientProvider, { client }, children);
	};
}

function availableCoupon(estimatedDiscount: bigint) {
	return {
		id: "voucher-1",
		templateId: "campaign-1",
		instanceId: "voucher-1",
		name: "Coupon",
		kind: "cash" as const,
		hasStore: true,
		applicableStoreId: "store-1",
		estimatedDiscount,
		thresholdAmountExact: BigInt(0),
	};
}

describe("useCartCoupons checkout refresh", () => {
	it("does not list vouchers when a selected group has no store card", async () => {
		const { result } = renderHook(
			() =>
				useCartCoupons({
					stores: [],
					currency: "TWD",
				}),
			{ wrapper: queryWrapper() },
		);

		await act(async () => {});
		expect(mocks.fetchAvailableCoupons).not.toHaveBeenCalled();
		expect(result.current.coupons).toEqual([]);
	});

	it("does not list vouchers when the cart currency is unknown", async () => {
		vi.useFakeTimers();
		renderHook(
			() =>
				useCartCoupons({
					stores: [{ storeId: "store-1", orderAmount: BigInt(500) }],
					currency: null,
				}),
			{ wrapper: queryWrapper() },
		);

		await act(async () => {
			await vi.advanceTimersByTimeAsync(1000);
		});
		expect(mocks.fetchAvailableCoupons).not.toHaveBeenCalled();
	});

	it("debounces checkout changes, uses the latest server estimate, and clears an unusable coupon", async () => {
		vi.useFakeTimers();
		const onUnusable = vi.fn();
		mocks.fetchAvailableCoupons
			.mockResolvedValueOnce({
				records: [availableCoupon(BigInt(80))],
				total: 1,
			})
			.mockResolvedValueOnce({
				records: [availableCoupon(BigInt(20))],
				total: 1,
			})
			.mockResolvedValueOnce({
				records: [availableCoupon(BigInt(0))],
				total: 1,
			});

		const { result, rerender } = renderHook(
			({ orderAmount }: { orderAmount: bigint }) =>
				useCartCoupons({
					stores: [{ storeId: "store-1", orderAmount }],
					currency: "TWD",
					selectedCoupon: {
						templateId: "campaign-1",
						instanceId: "voucher-1",
					},
					onUnusable,
				}),
			{ initialProps: { orderAmount: BigInt(500) }, wrapper: queryWrapper() },
		);

		await act(async () => {
			await vi.advanceTimersByTimeAsync(300);
		});
		expect(mocks.fetchAvailableCoupons).toHaveBeenLastCalledWith({
			stores: [{ storeId: "store-1", orderAmount: BigInt(500) }],
			currency: "TWD",
			pageSize: 50,
		});
		await vi.waitFor(() =>
			expect(result.current.coupons[0]?.estimatedDiscount).toBe(BigInt(80)),
		);
		expect(result.current.coupons[0]?.estimatedDiscount).toBe(BigInt(80));
		expect(onUnusable).not.toHaveBeenCalled();

		rerender({ orderAmount: BigInt(200) });
		expect(result.current.coupons).toEqual([]);
		expect(onUnusable).not.toHaveBeenCalled();
		await act(async () => {
			await vi.advanceTimersByTimeAsync(299);
		});
		expect(mocks.fetchAvailableCoupons).toHaveBeenCalledTimes(1);
		await act(async () => {
			await vi.advanceTimersByTimeAsync(1);
		});
		expect(mocks.fetchAvailableCoupons).toHaveBeenLastCalledWith({
			stores: [{ storeId: "store-1", orderAmount: BigInt(200) }],
			currency: "TWD",
			pageSize: 50,
		});
		await vi.waitFor(() =>
			expect(result.current.coupons[0]?.estimatedDiscount).toBe(BigInt(20)),
		);
		expect(result.current.coupons[0]?.estimatedDiscount).toBe(BigInt(20));
		expect(onUnusable).not.toHaveBeenCalled();

		rerender({ orderAmount: BigInt(50) });
		await act(async () => {
			await vi.advanceTimersByTimeAsync(300);
		});
		await vi.waitFor(() =>
			expect(result.current.coupons[0]?.estimatedDiscount).toBe(BigInt(0)),
		);
		expect(result.current.coupons[0]?.estimatedDiscount).toBe(BigInt(0));
		expect(onUnusable).toHaveBeenCalledTimes(1);
	});
});
