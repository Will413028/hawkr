import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { describe, expect, it } from "vitest";
import {
	SELLER_FOOTER_ITEMS,
	SELLER_NAV_GROUPS,
} from "@/features/seller-center/components/sellerNav";
import {
	DELEGATED_HIDDEN_HREFS,
	delegatedAreaOperable,
	isDelegatedHiddenHref,
} from "./nav-policy";

const DELEGATED_VISIBLE_HREFS = new Set([
	"/seller-center/dashboard",
	"/seller-center/orders",
	"/seller-center/products",
	"/seller-center/inventory",
	"/seller-center/posts",
	"/seller-center/coupons",
	"/seller-center/customers",
	"/seller-center/me",
	"/seller-center/messages",
]);

const ALL_NAV_HREFS = [
	...SELLER_NAV_GROUPS.flatMap((group) => group.items.map((item) => item.href)),
	...SELLER_FOOTER_ITEMS.map((item) => item.href),
];

describe("delegated nav policy", () => {
	it("forces an explicit hidden/visible decision for every seller nav item", () => {
		const undecided = ALL_NAV_HREFS.filter(
			(href) =>
				!DELEGATED_HIDDEN_HREFS.has(href) && !DELEGATED_VISIBLE_HREFS.has(href),
		);
		expect(
			undecided,
			`新增賣家選單項時必須決定代行可見性（58A C08）。未決定就是默認對代行開放：\n${undecided.join("\n")}`,
		).toEqual([]);
	});

	it("hides the seller-owned notification inbox from delegated operators", () => {
		expect(isDelegatedHiddenHref("/seller-center/notifications")).toBe(true);
		expect(
			isDelegatedHiddenHref("/seller-center/notifications/preferences"),
		).toBe(false);
	});

	it("opens the orders entry only with the read capability", () => {
		expect(isDelegatedHiddenHref("/seller-center/orders")).toBe(false);
		expect(
			delegatedAreaOperable("/seller-center/orders", [Capability.ORDERS_READ]),
		).toBe(true);
		expect(delegatedAreaOperable("/seller-center/orders", [])).toBe(false);
	});

	it("keeps the pre-existing hidden entries", () => {
		expect(isDelegatedHiddenHref("/seller-center/earnings")).toBe(true);
		expect(isDelegatedHiddenHref("/seller-center/preview")).toBe(true);
	});
});
