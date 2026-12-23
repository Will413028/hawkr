// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({ capabilities: [] as string[] }));

vi.mock("@/lib/seller-data/scope", () => ({
	useSellerDataScope: () => ({
		hasCapability: (capability: string) =>
			mocks.capabilities.includes(capability),
		repos: {},
	}),
}));

import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import { SellerProfileBranding } from "./SellerProfileBranding";

function mount(capabilities: string[]) {
	mocks.capabilities = capabilities;
	return render(
		React.createElement(SellerProfileBranding, {
			logoUrl: "",
			coverUrl: "",
			storeName: "山田農場",
			accountId: "1",
			storeCode: "2",
			description: "",
			city: "",
			district: "",
			storeEtag: "e1",
			onSaved: () => {},
			onError: () => {},
		}),
		{ wrapper: IntlTestWrapper },
	);
}

afterEach(() => cleanup());

describe("SellerProfileBranding upload buttons", () => {
	it("offers uploads when the store may be edited and files may be uploaded", () => {
		const { container } = mount(["storefront.write", "media.upload"]);
		expect(container.querySelector('input[type="file"]')).not.toBeNull();
	});

	it.each([[["storefront.write"]], [["media.upload"]]])(
		"offers none with only %s",
		(capabilities) => {
			const { container } = mount(capabilities);
			expect(container.querySelector('input[type="file"]')).toBeNull();
			expect(screen.queryByRole("button", { name: /上傳|更換/ })).toBeNull();
		},
	);
});
