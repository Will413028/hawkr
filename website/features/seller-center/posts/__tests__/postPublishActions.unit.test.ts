import { describe, expect, it } from "vitest";
import { PostPublishStatus } from "@/lib/codemeta/enums";
import {
	isExpandingPublishTarget,
	postPublishToggleTarget,
} from "../postPublishActions";

describe("postPublishToggleTarget", () => {
	it("未發布 → 發布", () => {
		expect(postPublishToggleTarget(PostPublishStatus.DRAFT)).toBe(
			PostPublishStatus.PUBLISHED,
		);
	});

	it("已下架 → 再次發布（回得到 4402）", () => {
		expect(postPublishToggleTarget(PostPublishStatus.UNPUBLISHED)).toBe(
			PostPublishStatus.PUBLISHED,
		);
	});

	it("已發布 → 下架", () => {
		expect(postPublishToggleTarget(PostPublishStatus.PUBLISHED)).toBe(
			PostPublishStatus.UNPUBLISHED,
		);
	});

	it("缺值／未知碼一律 null（上游沒給 ≠ 已發布）", () => {
		expect(postPublishToggleTarget(undefined)).toBeNull();
		expect(postPublishToggleTarget("")).toBeNull();
		expect(postPublishToggleTarget("4004")).toBeNull();
	});

	it("沒有任何輸入吐得出 4401（賣家回不到未發布）", () => {
		for (const input of [
			PostPublishStatus.DRAFT,
			PostPublishStatus.PUBLISHED,
			PostPublishStatus.UNPUBLISHED,
			undefined,
			"",
			"4401",
			"9999",
		]) {
			expect(postPublishToggleTarget(input)).not.toBe(PostPublishStatus.DRAFT);
		}
	});
});

describe("isExpandingPublishTarget", () => {
	it("發布是擴張型", () => {
		expect(isExpandingPublishTarget(PostPublishStatus.PUBLISHED)).toBe(true);
	});
	it("下架是收縮型", () => {
		expect(isExpandingPublishTarget(PostPublishStatus.UNPUBLISHED)).toBe(false);
	});
});
