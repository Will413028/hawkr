// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import {
	CartLineSchema,
	CartSchema,
	CartStoreGroupSchema,
} from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const cartRepo = vi.hoisted(() => ({
	addToCart: vi.fn(),
	chooseShipping: vi.fn(),
	clearCart: vi.fn(),
	loadCart: vi.fn(),
	removeFromCart: vi.fn(),
	setCartQuantity: vi.fn(),
}));
const identity = vi.hoisted(() => ({
	accountId: "buyer-1",
	activeRole: null,
}));
const defaultError = vi.hoisted(() =>
	Object.assign(() => "default-error", {
		coded: (ref: { code: string }) => ref.code,
	}),
);

vi.mock("@/lib/cart", () => ({
	...cartRepo,
	CART_UPDATED_EVENT: "hawkr:cart-updated",
}));
vi.mock("@/lib/auth/use-account-status", () => ({
	useAccountStatus: () => "signedIn",
}));
vi.mock("./useQueryIdentity", () => ({
	useQueryIdentity: () => identity,
}));
vi.mock("@/lib/i18n/ui-text", () => ({
	useDefaultErrorText: () => defaultError,
}));

import { CodedError } from "@/lib/errors/coded";
import { minorUnitsOrZero } from "@/lib/money/minor-units";
import { twd } from "@/tests/helpers/money";
import { useCart } from "./useCart";

afterEach(cleanup);

beforeEach(() => {
	vi.clearAllMocks();
});

function cart(title: string) {
	return create(CartSchema, {
		totalQuantity: 1,
		groups: [
			create(CartStoreGroupSchema, {
				selectedSubtotal: twd(17),
				lines: [
					create(CartLineSchema, {
						skuId: "sku-1",
						productId: "product-1",
						title,
						quantity: 1,
						availableQuantity: 5,
						maxQuantity: 5,
						maxQuantityMessage: {
							locale: "zh-TW",
							message: "這個商品規格目前只剩 5 件",
						},
					}),
				],
			}),
		],
	});
}

function cartWithLines(
	lines: Array<{ skuId: string; title: string }>,
	selectedSubtotal: bigint,
) {
	return create(CartSchema, {
		totalQuantity: lines.length,
		groups: [
			create(CartStoreGroupSchema, {
				selectedSubtotal: twd(selectedSubtotal),
				lines: lines.map(({ skuId, title }) =>
					create(CartLineSchema, {
						skuId,
						productId: `product-${skuId}`,
						title,
						quantity: 1,
						availableQuantity: 5,
						maxQuantity: 5,
						maxQuantityMessage: {
							locale: "zh-TW",
							message: "這個商品規格目前只剩 5 件",
						},
					}),
				),
			}),
		],
	});
}

function queryWrapper() {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false, gcTime: Infinity } },
	});
	return {
		client,
		Wrapper: ({ children }: { children: React.ReactNode }) =>
			React.createElement(QueryClientProvider, { client }, children),
	};
}

describe("useCart write and preview behavior", () => {
	it("uses a post-write read after cancelling an in-flight stale cart read", async () => {
		let resolveInitial!: (value: ReturnType<typeof cart>) => void;
		cartRepo.loadCart
			.mockImplementationOnce(
				() =>
					new Promise((resolve) => {
						resolveInitial = resolve;
					}),
			)
			.mockResolvedValueOnce(cart("post-write"));
		cartRepo.addToCart.mockResolvedValue(cart("write-response"));
		const { Wrapper } = queryWrapper();
		const { result } = renderHook(() => useCart(["sku-1"]), {
			wrapper: Wrapper,
		});
		await waitFor(() => expect(cartRepo.loadCart).toHaveBeenCalledTimes(1));

		let outcome: Awaited<ReturnType<typeof result.current.add>> | undefined;
		let mutation!: Promise<Awaited<ReturnType<typeof result.current.add>>>;
		act(() => {
			mutation = result.current.add("sku-1", 1);
		});
		await waitFor(() => expect(cartRepo.addToCart).toHaveBeenCalledTimes(1));
		await act(async () => {
			await Promise.resolve();
		});
		resolveInitial(cart("stale-read"));
		outcome = await mutation;

		await waitFor(() =>
			expect(result.current.items[0]?.title).toBe("post-write"),
		);
		expect(cartRepo.loadCart).toHaveBeenCalledTimes(2);
		expect(outcome?.ok).toBe(true);
	});

	it("persists the chosen shipping option with the selected lines and re-reads the preview", async () => {
		cartRepo.loadCart
			.mockResolvedValueOnce(cart("before"))
			.mockResolvedValueOnce(cart("after"));
		cartRepo.chooseShipping.mockResolvedValue(cart("write-response"));
		const { Wrapper } = queryWrapper();
		const { result } = renderHook(() => useCart(["sku-2", "sku-1"]), {
			wrapper: Wrapper,
		});
		await waitFor(() => expect(result.current.items[0]?.title).toBe("before"));

		let outcome:
			| Awaited<ReturnType<typeof result.current.selectShipping>>
			| undefined;
		await act(async () => {
			outcome = await result.current.selectShipping("store-1", "2");
		});

		expect(outcome?.ok).toBe(true);
		expect(cartRepo.chooseShipping).toHaveBeenCalledWith("store-1", "2", [
			"sku-1",
			"sku-2",
		]);
		await waitFor(() => expect(result.current.items[0]?.title).toBe("after"));
	});

	it("keeps a successful remove successful when the selection preview read fails", async () => {
		cartRepo.loadCart
			.mockResolvedValueOnce(cart("before"))
			.mockRejectedValueOnce(new Error("preview failed"));
		cartRepo.removeFromCart.mockResolvedValue(cart("write-response"));
		const { Wrapper } = queryWrapper();
		const { result } = renderHook(() => useCart(["sku-1", "sku-2"]), {
			wrapper: Wrapper,
		});
		await waitFor(() => expect(result.current.items[0]?.title).toBe("before"));

		let outcome: Awaited<ReturnType<typeof result.current.remove>> | undefined;
		await act(async () => {
			outcome = await result.current.remove("sku-1");
		});

		expect(outcome?.ok).toBe(true);
		expect(cartRepo.removeFromCart).toHaveBeenCalledTimes(1);
	});

	it("returns success and exposes a failed preview read after a quantity write", async () => {
		cartRepo.loadCart
			.mockResolvedValueOnce(cart("before"))
			.mockRejectedValueOnce(new CodedError("common.actionFailed"));
		cartRepo.setCartQuantity.mockResolvedValue(cart("write-response"));
		const { Wrapper } = queryWrapper();
		const { result } = renderHook(() => useCart(["sku-1"]), {
			wrapper: Wrapper,
		});
		await waitFor(() => expect(result.current.items[0]?.title).toBe("before"));

		let outcome:
			| Awaited<ReturnType<typeof result.current.updateQty>>
			| undefined;
		await act(async () => {
			outcome = await result.current.updateQty("sku-1", 2);
		});

		expect(outcome?.ok).toBe(true);
		expect(cartRepo.setCartQuantity).toHaveBeenCalledTimes(1);
		await waitFor(() =>
			expect(result.current.error).toBe("common.actionFailed"),
		);
		expect(result.current.selectionPreviewReady).toBe(false);
	});

	it("does not expose an empty-selection subtotal as ready when removing one selected line", async () => {
		const initialCart = cartWithLines(
			[
				{ skuId: "sku-a", title: "A" },
				{ skuId: "sku-b", title: "B" },
			],
			BigInt(300),
		);
		const selectedCart = cartWithLines(
			[{ skuId: "sku-b", title: "B" }],
			BigInt(200),
		);
		const writtenCart = cartWithLines(
			[{ skuId: "sku-b", title: "B" }],
			BigInt(0),
		);
		let resolveNextSelection!: (
			value: ReturnType<typeof cartWithLines>,
		) => void;
		const nextSelectionRead = new Promise<ReturnType<typeof cartWithLines>>(
			(resolve) => {
				resolveNextSelection = resolve;
			},
		);
		cartRepo.loadCart
			.mockResolvedValueOnce(initialCart)
			.mockImplementation((selectedSkuIds: readonly string[]) =>
				selectedSkuIds.includes("sku-a")
					? Promise.resolve(selectedCart)
					: nextSelectionRead,
			);
		cartRepo.removeFromCart.mockResolvedValue(writtenCart);
		const { Wrapper, client } = queryWrapper();
		const observations: Array<{ ready: boolean; subtotal: bigint }> = [];
		const hook = renderHook(
			({ skuIds }: { skuIds: string[] }) => {
				const value = useCart(skuIds);
				observations.push({
					ready: value.selectionPreviewReady,
					subtotal: value.groups.reduce(
						(sum, group) => sum + minorUnitsOrZero(group.selectedSubtotal),
						BigInt(0),
					),
				});
				return value;
			},
			{
				initialProps: { skuIds: ["sku-a", "sku-b"] },
				wrapper: Wrapper,
			},
		);
		await waitFor(() =>
			expect(hook.result.current.selectionPreviewReady).toBe(true),
		);

		await act(async () => {
			await hook.result.current.remove("sku-a");
		});
		await waitFor(() =>
			expect(hook.result.current.items.map((item) => item.skuId)).toEqual([
				"sku-b",
			]),
		);
		expect(hook.result.current.selectionPreviewReady).toBe(false);
		hook.rerender({ skuIds: ["sku-b"] });
		expect(hook.result.current.selectionPreviewReady).toBe(false);
		await act(async () => {
			resolveNextSelection(selectedCart);
		});
		await waitFor(() =>
			expect(hook.result.current.selectionPreviewReady).toBe(true),
		);

		expect(
			observations.some(
				({ ready, subtotal }) => ready && subtotal === BigInt(0),
			),
		).toBe(false);
		expect(hook.result.current.groups[0]?.selectedSubtotal?.units).toBe(
			BigInt(200),
		);
		expect(
			client
				.getQueryCache()
				.getAll()
				.some((query) => query.state.data === writtenCart),
		).toBe(false);
	});

	it("keeps a ready preview after a rejected write", async () => {
		cartRepo.loadCart.mockResolvedValue(cart("before"));
		cartRepo.addToCart.mockRejectedValue(new CodedError("upload.cancelled"));
		const { Wrapper } = queryWrapper();
		const { result } = renderHook(() => useCart(["sku-1"]), {
			wrapper: Wrapper,
		});
		await waitFor(() =>
			expect(result.current.selectionPreviewReady).toBe(true),
		);

		await act(async () => {
			await result.current.add("sku-2", 1);
		});

		expect(result.current.error).toBe("upload.cancelled");
		expect(result.current.selectionPreviewReady).toBe(true);
		expect(result.current.groups[0]?.selectedSubtotal?.units).toBe(BigInt(17));
	});

	it("does not resubscribe to cart updates when the default empty selection rerenders", async () => {
		cartRepo.loadCart.mockResolvedValue(create(CartSchema, {}));
		const listener = vi.spyOn(window, "addEventListener");
		const { Wrapper } = queryWrapper();
		const hook = renderHook(() => useCart(), { wrapper: Wrapper });
		await waitFor(() => expect(hook.result.current.loading).toBe(false));
		const subscriptions = listener.mock.calls.filter(
			([type]) => type === "hawkr:cart-updated",
		).length;
		hook.rerender();
		const nextSubscriptions = listener.mock.calls.filter(
			([type]) => type === "hawkr:cart-updated",
		).length;
		expect(nextSubscriptions).toBe(subscriptions);
		listener.mockRestore();
	});
});
