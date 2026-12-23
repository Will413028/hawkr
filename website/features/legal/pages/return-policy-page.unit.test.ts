import * as React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { faqCategoriesFor, helpText } from "@/lib/content/help";
import ReturnPolicyPage from "./ReturnPolicyPage";

describe("return policy page", () => {
	const markup = renderToStaticMarkup(React.createElement(ReturnPolicyPage));

	it("shows every return question of the FAQ with the same answer", () => {
		const items =
			faqCategoriesFor("zh-TW").find(
				(category) => category.id === "buyer-return",
			)?.items ?? [];
		expect(items.length).toBeGreaterThan(0);
		for (const item of items) {
			expect(markup).toContain(item.q);
			expect(markup).toContain(item.a);
		}
	});

	it("states every return and not-received rule", () => {
		const { rules } = helpText["zh-TW"];
		for (const rule of [
			rules.sellerReply,
			rules.notReceived,
			rules.receiptTimeout,
			rules.deduction,
			rules.rejection,
			rules.completion,
		]) {
			expect(markup).toContain(rule);
		}
	});
});
