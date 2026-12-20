// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import {
	CartLineSchema,
	CartStoreGroupSchema,
	type ShippingFeePreview,
	ShippingFeePreviewSchema,
	ShippingOptionPreviewSchema,
} from "@hawkr/api/gen/hawkr/cart/v1alpha1/cart_pb";
import { PostalAddressSchema } from "@hawkr/api/gen/hawkr/common/v1alpha1/postal_address_pb";
import { StoreCardSchema } from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import { NextIntlClientProvider } from "next-intl";
import * as React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

vi.mock("@/lib/seller/useStoreCardViews", () => ({
	useStoreCardText: () => ({
		paused: "paused",
		closed: "closed",
		closedStore: "store",
	}),
}));
vi.mock("@/components/shared/AppImage", () => ({ default: () => null }));
vi.mock("@/components/shared/Avatar", () => ({ default: () => null }));
vi.mock("@/components/shared/AppIcon", () => ({ default: () => null }));
vi.mock("@/components/shared/Link", async () => {
	const React = await import("react");
	return {
		default: (props: { href: string; children?: React.ReactNode }) =>
			React.createElement("a", { href: props.href }, props.children),
	};
});
vi.mock("@/components/ui/Button", async () => {
	const React = await import("react");
	return {
		default: (props: { children?: React.ReactNode }) =>
			React.createElement("button", null, props.children),
	};
});

import messages from "@/messages/zh-TW.json";
import { twd } from "@/tests/helpers/money";
import { SellerGroupCard } from "./components/SellerGroupCard";
import { ShippingBasisLine } from "./components/ShippingBasisLine";
import { shippingFeeSegment } from "./shippingFeeSegment";

function preview(fee: ShippingFeePreview["fee"]): ShippingFeePreview {
	return create(ShippingFeePreviewSchema, { fee });
}

function provide(child: React.ReactElement) {
	return React.createElement(
		NextIntlClientProvider,
		{ locale: "zh-TW", messages, timeZone: "Asia/Taipei", children: null },
		child,
	);
}

function renderGroup(fee: ShippingFeePreview) {
	const group = create(CartStoreGroupSchema, {
		store: create(StoreCardSchema, { id: "store-1", name: "店家" }),
		lines: [
			create(CartLineSchema, {
				skuId: "sku-1",
				productId: "product-1",
				title: "商品",
				quantity: 1,
				availableQuantity: 1,
				maxQuantity: 1,
			}),
		],
		selectedSubtotal: twd(100),
		shippingFeePreview: fee,
	});
	return renderToStaticMarkup(
		provide(
			React.createElement(SellerGroupCard, {
				group,
				groupKey: "store-1",
				isLocked: false,
				selected: { "sku-1": true },
				editingQty: {},
				onToggleGroup: () => {},
				onToggleItem: () => {},
				onChangeQty: () => {},
				onCommitQty: () => {},
				onUpdateQty: () => {},
				onSaveForLater: () => {},
				onRemove: () => {},
			}),
		),
	);
}

describe("shipping fee segment", () => {
	it("maps every preview state to its segment", () => {
		expect(shippingFeeSegment(undefined)).toBeUndefined();
		expect(
			shippingFeeSegment(preview({ case: "amount", value: twd(60) })),
		).toEqual({ kind: "amount", amount: BigInt(60) });
		expect(
			shippingFeeSegment(preview({ case: "amount", value: twd(0) })),
		).toEqual({ kind: "free" });
		expect(
			shippingFeeSegment(preview({ case: "addressRequired", value: true })),
		).toEqual({ kind: "pending" });
		expect(
			shippingFeeSegment(preview({ case: "notServed", value: true })),
		).toEqual({ kind: "notServed" });
		expect(
			shippingFeeSegment(preview({ case: "notConfigured", value: true })),
		).toEqual({ kind: "notConfigured" });
	});
});

describe("seller summary shipping segment", () => {
	it("shows the amount and the free label", () => {
		expect(renderGroup(preview({ case: "amount", value: twd(60) }))).toContain(
			"・運費 NT$ 60",
		);
		expect(renderGroup(preview({ case: "amount", value: twd(0) }))).toContain(
			"・免運",
		);
	});

	it("shows the pending label without the danger style", () => {
		const html = renderGroup(preview({ case: "addressRequired", value: true }));
		expect(html).toContain("・運費待定");
		expect(html).not.toContain("cart-page__shipping-not-served");
	});

	it("shows not served in the danger style", () => {
		const html = renderGroup(preview({ case: "notServed", value: true }));
		expect(html).toMatch(
			/cart-page__shipping-not-served[^>]*>・此店家不寄送到你的預設地址/,
		);
	});

	it("shows the not configured label without the danger style", () => {
		const html = renderGroup(preview({ case: "notConfigured", value: true }));
		expect(html).toContain("・店家尚未設定運費");
		expect(html).not.toContain("cart-page__shipping-not-served");
	});
});

function optionsPreview(count: number, selected: string, changed = false) {
	return create(ShippingFeePreviewSchema, {
		fee: { case: "amount", value: twd(60) },
		options: Array.from({ length: count }, (_, i) =>
			create(ShippingOptionPreviewSchema, {
				handle: String(i + 1),
				name: `方式${i + 1}`,
				amount: twd(60 + i * 90),
			}),
		),
		selectedOptionHandle: selected,
		selectionChanged: changed,
	});
}

describe("shipping method selector", () => {
	it("shows no selector for a single option", () => {
		const html = renderGroup(optionsPreview(1, "1"));
		expect(html).not.toContain("寄送方式");
		expect(html).not.toContain('type="radio"');
	});

	it("shows radios with the fee of each option for up to three options", () => {
		const html = renderGroup(optionsPreview(2, "2"));
		expect(html.match(/type="radio"/g)).toHaveLength(2);
		expect(html).toContain("方式1 NT$ 60");
		expect(html).toContain("方式2 NT$ 150");
		expect(html).toMatch(/checked=""[^>]*\/?><span>方式2 NT\$ 150/);
		expect(html).not.toMatch(/checked=""[^>]*\/?><span>方式1/);
	});

	it("uses a dropdown for more than three options", () => {
		const html = renderGroup(optionsPreview(4, "1"));
		expect(html).not.toContain('type="radio"');
		expect(html).toContain("寄送方式");
	});

	it("explains a fallback to the cheapest option", () => {
		expect(renderGroup(optionsPreview(2, "1", true))).toContain(
			"原寄送方式已停用，已改為 方式1",
		);
		expect(renderGroup(optionsPreview(2, "1"))).not.toContain(
			"原寄送方式已停用",
		);
	});
});

describe("shipping basis line", () => {
	it("names the default address area and links to the address book", () => {
		const html = renderToStaticMarkup(
			provide(
				React.createElement(ShippingBasisLine, {
					destination: create(PostalAddressSchema, {
						regionCode: "TW",
						administrativeArea: "63000",
						locality: "63000050",
					}),
				}),
			),
		);
		expect(html).toContain("運費依預設地址（臺北市中正區）試算");
		expect(html).toContain('href="/account/addresses"');
		expect(html).toContain("變更");
	});

	it("still names the default address when it is outside Taiwan", () => {
		const html = renderToStaticMarkup(
			provide(
				React.createElement(ShippingBasisLine, {
					destination: create(PostalAddressSchema, {
						regionCode: "JP",
						administrativeArea: "13",
						locality: "Shibuya",
					}),
				}),
			),
		);
		expect(html).toContain("運費依預設地址（JP 13 Shibuya）試算");
		expect(html).toContain('data-shipping-basis="address"');
		expect(html).not.toContain("新增地址");
	});

	it("falls back to the raw codes for a Taiwan locality the table does not know", () => {
		const html = renderToStaticMarkup(
			provide(
				React.createElement(ShippingBasisLine, {
					destination: create(PostalAddressSchema, {
						regionCode: "TW",
						administrativeArea: "99999",
						locality: "99999999",
					}),
				}),
			),
		);
		expect(html).toContain('data-shipping-basis="address"');
	});

	it("asks for a default address when there is none", () => {
		const html = renderToStaticMarkup(
			provide(
				React.createElement(ShippingBasisLine, { destination: undefined }),
			),
		);
		expect(html).toContain("設定預設收件地址後即可試算運費");
		expect(html).toContain("新增地址");
	});
});
