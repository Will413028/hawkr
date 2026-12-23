import type { BuyerOrder } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import type { CartLine, CartStoreGroup } from "@/lib/cart";
import type { MarketProductItem } from "@/lib/market/types";
import { minorNumber } from "@/lib/money/minor-units";
import { setUserProperties, track } from "./gtag";
import {
	cartGroupsToGA4,
	cartItemToGA4,
	cartLinesCurrency,
	marketItemToGA4,
	moneyParams,
	orderLineToGA4,
	sumValue,
} from "./items";
import type { AnalyticsRole, GA4Item } from "./types";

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

export function trackViewItem(
	item: GA4Item,
	currency: string | undefined,
): void {
	track("view_item", {
		...moneyParams(currency, item.price ?? 0),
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
		...moneyParams(cartLinesCurrency([line]), (item.price ?? 0) * quantity),
		items: [item],
	});
}

export function trackRemoveFromCart(
	cartItem: CartLine,
	sellerName?: string,
): void {
	const item = cartItemToGA4(cartItem, sellerName);
	track("remove_from_cart", {
		...moneyParams(
			cartLinesCurrency([cartItem]),
			(item.price ?? 0) * (item.quantity ?? 1),
		),
		items: [item],
	});
}

export function trackViewCart(groups: CartStoreGroup[]): void {
	const items = cartGroupsToGA4(groups);
	if (items.length === 0) return;
	track("view_cart", {
		...moneyParams(
			cartLinesCurrency(groups.flatMap((group) => group.lines)),
			sumValue(items),
		),
		items,
	});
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
	currency?: string;
}): void {
	track("add_to_wishlist", {
		...(args.price === undefined ? {} : moneyParams(args.currency, args.price)),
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
		...moneyParams(cartLinesCurrency(cartItems), ctx.value),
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
		...moneyParams(cartLinesCurrency(cartItems), ctx.value),
		payment_type: ctx.paymentType,
		...(ctx.coupon ? { coupon: ctx.coupon } : {}),
		items: cartItemsWithSellerName(cartItems, groups),
	});
}

export interface PurchaseParams {
	transaction_id: string;
	value?: number;
	currency?: string;
	shipping?: number;
	items: GA4Item[];
}

export function buildPurchaseParams(
	order: BuyerOrder,
	currency: string | undefined,
): PurchaseParams {
	const shipping = minorNumber(order.amounts?.shippingFee);
	return {
		transaction_id: order.orderNo,
		...moneyParams(currency, minorNumber(order.amounts?.payableAmount)),
		...(currency !== undefined && shipping > 0 ? { shipping } : {}),
		items: order.lines.map(orderLineToGA4),
	};
}

export function trackPurchase(
	order: BuyerOrder,
	currency: string | undefined,
): void {
	track("purchase", { ...buildPurchaseParams(order, currency) });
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
