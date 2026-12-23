import { createTranslator } from "next-intl";
import { createElement, type ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import BrandStoryTrailSection from "@/features/about/components/BrandStoryTrailSection";
import HowItWorksDemoSection from "@/features/about/components/HowItWorksDemoSection";
import SellerPartnerExpansion from "@/features/seller/landing/components/SellerPartnerExpansion";
import { messagesFor } from "@/lib/intl/config";
import { headingTags } from "@/lib/intl/heading-tags";

vi.mock("@/components/shared/AppImage", () => ({ default: () => null }));
vi.mock("@/components/shared/BrandLogo", () => ({ default: () => null }));
vi.mock("@/features/seller/landing/components/SellerSpotlightCard", () => ({
	default: ({ children }: { children: ReactNode }) => children,
}));

function headings(node: ReactNode): string[] {
	const html = renderToStaticMarkup(node);
	return [...html.matchAll(/<h([1-3])[^>]*>(.*?)<\/h\1>/g)].map(([, , inner]) =>
		(inner ?? "").replace(/<[^>]+>/g, "").replaceAll("&#x27;", "'"),
	);
}

const t = createTranslator({
	locale: "en",
	messages: messagesFor("en"),
	namespace: "content",
});

describe("English headings keep the spaces between their parts", () => {
	it("in the rendered sections", () => {
		expect(
			headings(createElement(HowItWorksDemoSection, { locale: "en" })),
		).toContain("From what you're looking for to your door, in a few steps");
		expect(
			headings(createElement(SellerPartnerExpansion, { locale: "en" })),
		).toContain("Have good products? Is listing them hard?");
		expect(
			headings(createElement(BrandStoryTrailSection, { locale: "en" })),
		).toEqual(
			expect.arrayContaining([
				"Why buy on Hawkr?",
				"Verified shops",
				"Protected orders",
				"Find independent finds",
			]),
		);
	});

	it.each([
		["about.heading", "Things you love, straight from the shop"],
		["homeProcess.heading", "From the shop into your everyday life"],
		["storefront.landingHeading", "Good products can also get noticed?"],
	] as const)("in %s", (key, text) => {
		expect(
			headings(createElement("h1", null, t.rich(key, headingTags))),
		).toEqual([text]);
	});
});
