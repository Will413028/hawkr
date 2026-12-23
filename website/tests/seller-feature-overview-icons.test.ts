import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { createTranslator, NextIntlClientProvider } from "next-intl";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import SellerFeatureOverview from "../features/seller/landing/components/SellerFeatureOverview";
import { sellerFeatureOverview } from "../features/seller/landing/sellerFeatureOverviewData";
import { messagesFor } from "../lib/intl/config";
import { defaultLocale } from "../lib/intl/locales";

const storefrontText = createTranslator({
	locale: defaultLocale,
	messages: messagesFor(defaultLocale),
	namespace: "content.storefront",
});
const SELLER_FEATURE_OVERVIEW = sellerFeatureOverview(storefrontText);

const ICON_COMPONENT_PATH = new URL(
	"../features/seller/landing/components/SellerFeatureOverviewIcon.tsx",
	import.meta.url,
);

const ICON_BY_FEATURE = {
	storefront: "home",
	products: "bag",
	inventory: "stock",
	orders: "document",
	customers: "users",
	content: "discount",
	messages: "message",
	operations: "chart",
} as const;

test("every seller feature heading maps to its own semantic icon", () => {
	assert.deepEqual(
		SELLER_FEATURE_OVERVIEW.map(({ icon }) => icon).sort(),
		Object.keys(ICON_BY_FEATURE).sort(),
	);
	assert.equal(new Set(Object.values(ICON_BY_FEATURE)).size, 8);

	const source = readFileSync(ICON_COMPONENT_PATH, "utf8");
	for (const [feature, icon] of Object.entries(ICON_BY_FEATURE)) {
		assert.match(source, new RegExp(`${feature}: "${icon}"`));
	}
});

test("the heading icon is a static decorative AppIcon", () => {
	const source = readFileSync(ICON_COMPONENT_PATH, "utf8");

	assert.match(source, /<AppIcon name=\{SELLER_FEATURE_ICONS\[icon\]\}/);
	assert.match(source, /aria-hidden="true"/);
	assert.doesNotMatch(source, /import\(|<svg|tabIndex|role="button"/);
});

test("server markup exposes eight decorative icons beside intact headings", () => {
	const html = renderToStaticMarkup(
		React.createElement(NextIntlClientProvider, {
			locale: defaultLocale,
			messages: messagesFor(defaultLocale),
			children: React.createElement(SellerFeatureOverview),
		}),
	);

	assert.equal((html.match(/data-seller-feature-icon=/g) ?? []).length, 8);
	assert.equal((html.match(/class="hk-app-icon/g) ?? []).length, 8);
	assert.equal((html.match(/aria-hidden="true"/g) ?? []).length >= 8, true);
	for (const group of SELLER_FEATURE_OVERVIEW) {
		assert.match(
			html,
			new RegExp(`<h3 id="${group.id}-title">${group.title}</h3>`),
		);
	}
});
