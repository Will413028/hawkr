import { create } from "@bufbuild/protobuf";
import {
	CartLineSchema,
	CartLineUnavailabilitySchema,
	CartStoreGroupSchema,
} from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import { StoreCardSchema } from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import { describe, expect, it } from "vitest";
import {
	cartSellerKeyOf,
	cartStoreIdForGroup,
	reconcileCartSelection,
	selectCartItem,
	selectCartSeller,
	selectedPurchasableLineCount,
} from "./cartSelection";

const line = (skuId: string, unavailable = false) =>
	create(CartLineSchema, {
		skuId,
		productId: `product-${skuId}`,
		title: skuId,
		quantity: 1,
		availableQuantity: 5,
		maxQuantity: unavailable ? 0 : 5,
		maxQuantityMessage: unavailable
			? undefined
			: { locale: "zh-TW", message: "這個商品規格目前只剩 5 件" },
		unavailability: unavailable
			? create(CartLineUnavailabilitySchema, {})
			: undefined,
	});
const farm = create(CartStoreGroupSchema, {
	store: create(StoreCardSchema, { id: "a", name: "農場" }),
	lines: [line("a1"), line("a2", true)],
});
const shop = create(CartStoreGroupSchema, {
	store: create(StoreCardSchema, { id: "b", name: "漁場" }),
	lines: [line("b1")],
});
const cardlessA = create(CartStoreGroupSchema, { lines: [line("cardless-a")] });
const cardlessB = create(CartStoreGroupSchema, { lines: [line("cardless-b")] });
const groups = [farm, shop];

describe("cart store selection", () => {
	it("defaults only a new cart to one purchasable store", () => {
		expect(reconcileCartSelection(groups, {}, true)).toEqual({
			a1: true,
			a2: false,
			b1: false,
		});
		expect(
			reconcileCartSelection(
				[
					create(CartStoreGroupSchema, {
						store: create(StoreCardSchema, { id: "a" }),
						lines: [line("a2", true)],
					}),
					shop,
				],
				{},
				true,
			),
		).toEqual({
			a2: false,
			b1: true,
		});
	});

	it("preserves a deliberate empty selection across hydration and refresh", () => {
		const previous = { a1: false, a2: false, b1: false };
		expect(reconcileCartSelection(groups, previous, true)).toEqual(previous);
		expect(reconcileCartSelection(groups, previous, false)).toEqual(previous);
	});

	it("does not silently choose another store after the last selected item is removed", () => {
		expect(
			reconcileCartSelection([shop], { a1: true, b1: false }, false),
		).toEqual({
			b1: false,
		});
	});

	it("normalizes cross-store selection while retaining unavailable rows", () => {
		expect(
			reconcileCartSelection(groups, { a1: true, a2: true, b1: true }, true),
		).toEqual({
			a1: true,
			a2: true,
			b1: false,
		});
	});

	it("retains unavailable rows in an explicitly selected store after refresh", () => {
		expect(
			reconcileCartSelection(groups, { a1: true, a2: true, b1: false }, false),
		).toEqual({
			a1: true,
			a2: true,
			b1: false,
		});
	});

	it("keeps a selected purchasable store when an earlier group has only unavailable rows", () => {
		const unavailableCardless = create(CartStoreGroupSchema, {
			lines: [line("missing-store-item", true)],
		});
		expect(
			reconcileCartSelection(
				[unavailableCardless, shop],
				{ "missing-store-item": true, b1: true },
				false,
			),
		).toEqual({
			"missing-store-item": false,
			b1: true,
		});
	});

	it("clears unavailable-only selection and reapplies empty-cart defaults", () => {
		const remaining = create(CartStoreGroupSchema, {
			store: create(StoreCardSchema, { id: "a", name: "農場" }),
			lines: [line("a2", true)],
		});
		const previous = { a2: true, b1: false };
		expect(reconcileCartSelection([remaining, shop], previous, false)).toEqual({
			a2: false,
			b1: false,
		});
		expect(reconcileCartSelection([remaining, shop], previous, true)).toEqual({
			a2: false,
			b1: true,
		});
	});

	it("counts selected purchasable lines but excludes unavailable ones", () => {
		expect(
			selectedPurchasableLineCount(farm.lines, { a1: true, a2: true }),
		).toBe(1);
	});

	it("switches stores atomically and retains unavailable rows for explicit bulk removal", () => {
		expect(selectCartSeller(groups, { b1: true }, "a", true)).toEqual({
			a1: true,
			a2: true,
			b1: false,
		});
		expect(
			selectCartSeller(groups, { a1: true, a2: true }, "a", false),
		).toEqual({
			a1: false,
			a2: false,
			b1: false,
		});
		expect(
			selectCartItem(groups, { a1: true, a2: true }, line("b1"), true),
		).toEqual({
			a1: false,
			a2: false,
			b1: true,
		});
	});

	it("keeps two groups without store cards independent and gives neither a voucher store id", () => {
		const cardlessGroups = [cardlessA, cardlessB];
		const firstKey = cartSellerKeyOf(cardlessA, 0);
		const secondKey = cartSellerKeyOf(cardlessB, 1);

		expect(firstKey).not.toBe(secondKey);
		expect(selectCartSeller(cardlessGroups, {}, firstKey, true)).toEqual({
			"cardless-a": true,
			"cardless-b": false,
		});
		expect(
			selectCartItem(
				cardlessGroups,
				{ "cardless-a": true },
				line("cardless-b"),
				true,
			),
		).toEqual({
			"cardless-a": false,
			"cardless-b": true,
		});
		expect(cartStoreIdForGroup(cardlessA)).toBeNull();
		expect(cartStoreIdForGroup(cardlessB)).toBeNull();
	});
});
