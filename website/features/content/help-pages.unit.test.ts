// @vitest-environment jsdom

import { cleanup, render } from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/components/shared/Link", () => ({
	default: ({ children }: { children: React.ReactNode }) =>
		React.createElement("a", null, children),
}));
vi.mock("@/features/content/shared/useReducedMotion", () => ({
	default: () => true,
}));
vi.mock("@/lib/auth/context", () => ({
	useAuth: () => ({ activeRole: null, status: "unknown" }),
}));

import FaqRoute, {
	generateMetadata as faqMetadata,
} from "@/app/[locale]/(content)/faq/page";
import SellerGuideRoute from "@/app/[locale]/(content)/seller-guide/page";
import FaqPage from "@/features/content/faq/FaqPage";
import SellerGuidePage from "@/features/content/seller-guide/SellerGuidePage";

afterEach(cleanup);

const HAN = /\p{Script=Han}/u;
const params = (locale: string) => ({ params: Promise.resolve({ locale }) });

async function faqRoute(locale: string) {
	const route = await FaqRoute(params(locale));
	const [jsonLd, page] = React.Children.toArray(
		route.props.children,
	) as React.ReactElement<Record<string, unknown>>[];
	return {
		schema: jsonLd.props.data as {
			inLanguage: string;
			mainEntity: { name: string; acceptedAnswer: { text: string } }[];
		},
		page: page.props as React.ComponentProps<typeof FaqPage>,
	};
}

describe("help pages in English", () => {
	it("renders the FAQ without Chinese", async () => {
		const { page } = await faqRoute("en");
		const { container } = render(React.createElement(FaqPage, page));
		expect(container.textContent).toContain("Frequently asked questions");
		expect(container.textContent).not.toMatch(HAN);
	});

	it("renders the seller guide without Chinese", async () => {
		const route = await SellerGuideRoute(params("en"));
		const { container } = render(
			React.createElement(SellerGuidePage, route.props),
		);
		expect(container.textContent).toContain("Seller guide");
		expect(container.textContent).not.toMatch(HAN);
	});

	it("publishes FAQ structured data and metadata in the page language", async () => {
		const { schema, page } = await faqRoute("en");
		expect(schema.inLanguage).toBe("en");
		expect(schema.mainEntity.map((entry) => entry.name)).toEqual(
			page.categories.flatMap((category) => category.items.map((i) => i.q)),
		);
		expect(JSON.stringify(schema)).not.toMatch(HAN);
		const metadata = await faqMetadata(params("en"));
		expect(metadata.description).not.toMatch(HAN);
	});
});
