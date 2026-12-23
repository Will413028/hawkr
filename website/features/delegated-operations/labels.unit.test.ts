import { describe, expect, it } from "vitest";
import { delegatedCapabilityChipLabels } from "./labels";

describe("delegatedCapabilityChipLabels", () => {
	it("shows media.upload as its own chip, outside every group", () => {
		expect(delegatedCapabilityChipLabels(["media.upload"])).toEqual([
			"上傳檔案",
		]);
		expect(
			delegatedCapabilityChipLabels(["products.read", "media.upload"]),
		).toContain("上傳檔案");
	});

	it("labels the delete capabilities from the shared catalog", () => {
		expect(
			delegatedCapabilityChipLabels(["posts.delete", "products.delete"]),
		).toEqual(["刪除貼文", "刪除商品"]);
	});

	it("skips a capability the catalog does not know", () => {
		expect(delegatedCapabilityChipLabels(["posts.teleport"])).toEqual([]);
	});
});
