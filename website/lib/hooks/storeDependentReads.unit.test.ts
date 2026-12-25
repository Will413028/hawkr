// @vitest-environment jsdom

import { OrderStatus } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
	fetchMyStore: vi.fn(),
	getMyOrderEarnings: vi.fn(),
	getMyPaymentAccount: vi.fn(),
}));

vi.mock("@/lib/auth/context", () => ({
	useAuth: () => ({ hasSeller: true, status: "signedIn" }),
}));
vi.mock("./useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "7", activeRole: "seller" }),
}));
vi.mock("@/lib/connect/seller", () => ({
	sellerAppClient: () => ({
		getMyOrderEarnings: mocks.getMyOrderEarnings,
		getMyPaymentAccount: mocks.getMyPaymentAccount,
	}),
}));
vi.mock("@/lib/seller-data/scope", () => ({
	useSellerDataScope: () => ({
		keys: {
			storefront: () => ["store"],
			order: (orderNo: string, params: object) => ["order", orderNo, params],
		},
		canRead: () => true,
		hasCapability: () => true,
		transport: undefined,
	}),
	useStorefrontRepo: () => ({ fetchMyStore: mocks.fetchMyStore }),
}));

import { useSellerOrderEarnings } from "./useSellerOrders";
import { useMyPaymentAccount } from "./useSellerSelf";

function setup() {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	const wrapper = ({ children }: { children: React.ReactNode }) =>
		React.createElement(QueryClientProvider, { client }, children);
	return { client, wrapper };
}

const MY_STORE = { store: { id: "11" } };

beforeEach(() => {
	for (const fn of Object.values(mocks)) fn.mockReset();
	mocks.getMyOrderEarnings.mockResolvedValue({ disputes: [] });
	mocks.getMyPaymentAccount.mockResolvedValue({ account: { status: 1 } });
});

afterEach(() => {
	cleanup();
});

describe("useSellerOrderEarnings 等店家", () => {
	const mount = () => {
		const { wrapper } = setup();
		return renderHook(
			() => useSellerOrderEarnings("A1", OrderStatus.COMPLETED),
			{ wrapper },
		);
	};

	it("店家還在讀取時是載入中", () => {
		mocks.fetchMyStore.mockReturnValue(new Promise(() => {}));
		const { result } = mount();
		expect(result.current.loading).toBe(true);
	});

	it("店家讀取失敗回錯誤，retry 重讀店家後再讀收入", async () => {
		mocks.fetchMyStore.mockRejectedValueOnce(new Error("store down"));
		mocks.fetchMyStore.mockResolvedValue(MY_STORE);
		const { result } = mount();
		await waitFor(() =>
			expect(result.current.error?.message).toBe("store down"),
		);

		await act(() => result.current.retry());

		expect(mocks.fetchMyStore).toHaveBeenCalledTimes(2);
		await waitFor(() => expect(result.current.error).toBeNull());
		await waitFor(() =>
			expect(mocks.getMyOrderEarnings).toHaveBeenCalledWith(
				{ storeId: "11", orderNo: "A1" },
				expect.anything(),
			),
		);
	});
});

describe("useMyPaymentAccount 等店家", () => {
	it("店家有快取而背景重讀失敗：不回店家的錯誤", async () => {
		mocks.fetchMyStore.mockRejectedValue(new Error("store down"));
		const { client, wrapper } = setup();
		client.setQueryData(["store"], MY_STORE, { updatedAt: 1 });
		const { result } = renderHook(() => useMyPaymentAccount(), { wrapper });
		await waitFor(() =>
			expect(client.getQueryState(["store"])?.error).toBeTruthy(),
		);
		await waitFor(() => expect(result.current.account).not.toBeNull());
		expect(result.current.error).toBeNull();
	});

	it("店家未知時回店家的錯誤，refetch 重讀店家", async () => {
		mocks.fetchMyStore.mockRejectedValueOnce(new Error("store down"));
		mocks.fetchMyStore.mockResolvedValue(MY_STORE);
		const { wrapper } = setup();
		const { result } = renderHook(() => useMyPaymentAccount(), { wrapper });
		await waitFor(() =>
			expect(result.current.error?.message).toBe("store down"),
		);

		await act(async () => {
			await result.current.refetch();
		});

		await waitFor(() => expect(result.current.error).toBeNull());
		expect(mocks.fetchMyStore).toHaveBeenCalledTimes(2);
	});
});
