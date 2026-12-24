import { create } from "@bufbuild/protobuf";
import { PostalAddressSchema } from "@hawkr/api/gen/hawkr/common/v1alpha1/postal_address_pb";
import { DeliveryAreaSchema } from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { describe, expect, it } from "vitest";
import { addressText } from "@/features/orders/components/orderPresentation";
import { deliveryAreaText as buyerAreaText } from "@/features/procurement-assistant/session-logic";
import { deliveryAreaText as sellerAreaText } from "@/features/seller-center/rfqs/presentation";

const TW = {
	regionCode: "TW",
	administrativeArea: "63000",
	locality: "63000050",
};
const JP = {
	regionCode: "JP",
	administrativeArea: "東京都",
	locality: "千代田区",
};

describe("address display by country", () => {
	it.each([
		["TW", TW, "臺北市中正區一號"],
		["JP", JP, "一號, 千代田区, 東京都, 日本"],
	])("shows a %s order address", (_, parts, text) => {
		const address = create(PostalAddressSchema, {
			...parts,
			addressLines: ["一號"],
		});
		expect(addressText(address, "zh-TW")).toBe(text);
	});

	it("shows the code of a malformed country instead of failing", () => {
		const address = create(PostalAddressSchema, {
			regionCode: "abc",
			addressLines: ["一號"],
		});
		expect(addressText(address, "zh-TW")).toBe("一號, abc");
	});

	it.each([
		["TW", TW, "臺北市中正區"],
		["JP", JP, "千代田区, 東京都, 日本"],
	])("shows a %s delivery area to both sides", (_, parts, text) => {
		expect(buyerAreaText(parts, "zh-TW")).toBe(text);
		expect(sellerAreaText(create(DeliveryAreaSchema, parts), "zh-TW")).toBe(
			text,
		);
	});
});
