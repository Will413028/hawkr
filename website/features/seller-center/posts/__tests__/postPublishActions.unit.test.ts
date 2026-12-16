import { describe, expect, it } from "vitest";
import { PostPublishStatus } from "@/lib/codemeta/enums";
import {
	isExpandingPublishTarget,
	POST_PUBLISH_CONFIRM_TEXT,
	POST_PUBLISH_SCHEDULED_CONFIRM_TEXT,
	postPublishConfirmText,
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

describe("postPublishConfirmText", () => {
	it("發布且有排程：確認文案後多一句取消排程", () => {
		expect(postPublishConfirmText(PostPublishStatus.PUBLISHED, true)).toBe(
			`${POST_PUBLISH_CONFIRM_TEXT[PostPublishStatus.PUBLISHED]}\n這則動態已排程，現在發布會取消排程。`,
		);
		expect(POST_PUBLISH_SCHEDULED_CONFIRM_TEXT).toBe(
			"這則動態已排程，現在發布會取消排程。",
		);
	});

	it("發布但沒有排程：只有原本的確認文案", () => {
		expect(postPublishConfirmText(PostPublishStatus.PUBLISHED, false)).toBe(
			POST_PUBLISH_CONFIRM_TEXT[PostPublishStatus.PUBLISHED],
		);
	});

	it("下架不加排程那句", () => {
		expect(postPublishConfirmText(PostPublishStatus.UNPUBLISHED, true)).toBe(
			POST_PUBLISH_CONFIRM_TEXT[PostPublishStatus.UNPUBLISHED],
		);
	});
});
