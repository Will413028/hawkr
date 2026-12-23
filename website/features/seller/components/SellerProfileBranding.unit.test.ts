// @vitest-environment jsdom
import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { cleanup, render, screen } from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({ capabilities: [] as number[] }));

vi.mock("@/lib/seller-data/scope", () => ({
	useSellerDataScope: () => ({
		hasCapability: (capability: Capability) =>
			mocks.capabilities.includes(capability),
	}),
	useStorefrontRepo: () => ({}),
	useMediaUploadRepo: () => ({}),
}));

import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import { SellerProfileBranding } from "./SellerProfileBranding";

function mount(capabilities: Capability[]) {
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
		const { container } = mount([
			Capability.STOREFRONT_WRITE,
			Capability.MEDIA_UPLOAD,
		]);
		expect(container.querySelector('input[type="file"]')).not.toBeNull();
	});

	it.each([[[Capability.STOREFRONT_WRITE]], [[Capability.MEDIA_UPLOAD]]])(
		"offers none with only %s",
		(capabilities) => {
			const { container } = mount(capabilities);
			expect(container.querySelector('input[type="file"]')).toBeNull();
			expect(screen.queryByRole("button", { name: /上傳|更換/ })).toBeNull();
		},
	);
});
