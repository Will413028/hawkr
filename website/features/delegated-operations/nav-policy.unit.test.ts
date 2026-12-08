import { describe, expect, it } from "vitest";
import {
	SELLER_FOOTER_ITEMS,
	SELLER_NAV_GROUPS,
} from "@/features/seller-center/components/sellerNav";
import { DELEGATED_HIDDEN_HREFS, isDelegatedHiddenHref } from "./nav-policy";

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

	it("hides the invoice module from the delegated workspace", () => {
		expect(isDelegatedHiddenHref("/seller-center/invoices")).toBe(true);
		expect(isDelegatedHiddenHref("/seller-center/invoices/documents")).toBe(
			false,
		);
	});

	it("hides the seller-owned notification inbox from delegated operators", () => {
		expect(isDelegatedHiddenHref("/seller-center/notifications")).toBe(true);
		expect(
			isDelegatedHiddenHref("/seller-center/notifications/preferences"),
		).toBe(false);
	});

	it("keeps the pre-existing hidden entries", () => {
		expect(isDelegatedHiddenHref("/seller-center/wallet")).toBe(true);
		expect(isDelegatedHiddenHref("/seller-center/preview")).toBe(true);
	});
});
