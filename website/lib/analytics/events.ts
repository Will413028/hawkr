import type { CartLine, CartStoreGroup } from "@/lib/cart";
import type { MarketProductItem } from "@/lib/market/types";
import type { Order } from "@/lib/orders/types";
import { setUserProperties, track } from "./gtag";
import {
	cartGroupsToGA4,
	cartItemToGA4,
	marketItemToGA4,
	numericAmount,
	orderItemToGA4,
	sumValue,
} from "./items";
import { type AnalyticsRole, CURRENCY, type GA4Item } from "./types";

interface ListContext {
	listId: string;
	listName: string;
}

export function trackViewItemList(
	products: MarketProductItem[],
	ctx: ListContext,
): void {
	if (products.length === 0) return;
	track("view_item_list", {
		item_list_id: ctx.listId,
		item_list_name: ctx.listName,
		items: products.map((p, i) => ({
			...marketItemToGA4(p, i),
			item_list_id: ctx.listId,
			item_list_name: ctx.listName,
		})),
	});
}

export function trackSelectItem(
	product: MarketProductItem,
	ctx: ListContext,
	index?: number,
): void {
	track("select_item", {
		item_list_id: ctx.listId,
		item_list_name: ctx.listName,
		items: [
			{
				...marketItemToGA4(product, index),
				item_list_id: ctx.listId,
				item_list_name: ctx.listName,
			},
		],
	});
}

export function trackViewItem(item: GA4Item): void {
	track("view_item", {
		currency: CURRENCY,
		value: item.price ?? 0,
		items: [item],
	});
}

export function trackAddToCart(
	line: CartLine,
	sellerName: string | undefined,
	quantity: number,
): void {
	const item = { ...cartItemToGA4(line, sellerName), quantity };
	track("add_to_cart", {
		currency: CURRENCY,
		value: (item.price ?? 0) * quantity,
		items: [item],
	});
}

export function trackRemoveFromCart(
	cartItem: CartLine,
	sellerName?: string,
): void {
	const item = cartItemToGA4(cartItem, sellerName);
	track("remove_from_cart", {
		currency: CURRENCY,
		value: (item.price ?? 0) * (item.quantity ?? 1),
		items: [item],
	});
}

export function trackViewCart(groups: CartStoreGroup[]): void {
	const items = cartGroupsToGA4(groups);
	if (items.length === 0) return;
	track("view_cart", { currency: CURRENCY, value: sumValue(items), items });
}

function cartItemsWithSellerName(
	cartItems: CartLine[],
	groups: CartStoreGroup[],
): GA4Item[] {
	const sellerNames = new Map(
		groups.flatMap((group) =>
			group.lines.map((line) => [line.skuId, group.store?.name] as const),
		),
	);
	return cartItems.map((item) =>
		cartItemToGA4(item, sellerNames.get(item.skuId)),
	);
}

export function trackAddToWishlist(args: {
	productId: string | number;
	productName?: string;
	price?: number;
}): void {
	track("add_to_wishlist", {
		currency: CURRENCY,
		value: args.price ?? 0,
		items: [
			{
				item_id: String(args.productId),
				item_name: args.productName ?? "",
				...(args.price ? { price: args.price } : {}),
			},
		],
	});
}

export function trackBeginCheckout(
	cartItems: CartLine[],
	ctx: { value: number; coupon?: string },
	groups: CartStoreGroup[],
): void {
	track("begin_checkout", {
		currency: CURRENCY,
		value: ctx.value,
		...(ctx.coupon ? { coupon: ctx.coupon } : {}),
		items: cartItemsWithSellerName(cartItems, groups),
	});
}

export function trackAddPaymentInfo(
	cartItems: CartLine[],
	ctx: { value: number; paymentType: string; coupon?: string },
	groups: CartStoreGroup[],
): void {
	track("add_payment_info", {
		currency: CURRENCY,
		value: ctx.value,
		payment_type: ctx.paymentType,
		...(ctx.coupon ? { coupon: ctx.coupon } : {}),
		items: cartItemsWithSellerName(cartItems, groups),
	});
}

export interface PurchaseParams {
	transaction_id: string;
	value: number;
	currency: string;
	shipping?: number;
	items: GA4Item[];
}

export function buildPurchaseParams(order: Order): PurchaseParams {
	const shipping = numericAmount(order.shippingFee) ?? 0;
	return {
		transaction_id: order.orderNo,
		value: numericAmount(order.totalActualAmount) ?? 0,
		currency: CURRENCY,
		...(shipping > 0 ? { shipping } : {}),
		items: order.items.map(orderItemToGA4),
	};
}

export function trackPurchase(order: Order): void {
	track("purchase", { ...buildPurchaseParams(order) });
}

export function trackLogin(method: "google" | "line"): void {
	setUserProperties({ login_method: method });
	track("login", { method });
}

export interface SellerLeadAnalyticsContext {
	plan: "starter" | "pro" | "undecided";
	billingCycle: "monthly" | "annual";
	serviceInterest: "none" | "managed";
}

export function trackSellerLead(context: SellerLeadAnalyticsContext): void {
	track("generate_lead", {
		lead_source: "seller_pricing",
		plan: context.plan,
		billing_cycle: context.billingCycle,
		service_interest: context.serviceInterest,
	});
}

export function trackSellerOnboardingCompleted(
	sellerProfileAction: "created" | "updated",
): void {
	track("seller_onboarding_completed", {
		completion_source: "seller_self_service",
		seller_profile_action: sellerProfileAction,
	});
}

export function roleProperty(
	role: AnalyticsRole | null,
): Record<string, string> {
	return { role: role ?? "anonymous" };
}
