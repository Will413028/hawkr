import { PostStatus } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import { describe, expect, it } from "vitest";
import {
	isExpandingPublishTarget,
	postPublishToggleTarget,
} from "../postPublishActions";

describe("postPublishToggleTarget", () => {
	it("未發布 → 發布", () => {
		expect(postPublishToggleTarget(PostStatus.DRAFT)).toBe(
			PostStatus.PUBLISHED,
		);
	});

	it("已下架 → 再次發布（回得到已發布）", () => {
		expect(postPublishToggleTarget(PostStatus.UNPUBLISHED)).toBe(
			PostStatus.PUBLISHED,
		);
	});

	it("已發布 → 下架", () => {
		expect(postPublishToggleTarget(PostStatus.PUBLISHED)).toBe(
			PostStatus.UNPUBLISHED,
		);
	});

	it("缺值／未知碼一律 null（上游沒給 ≠ 已發布）", () => {
		expect(postPublishToggleTarget(undefined)).toBeNull();
		expect(postPublishToggleTarget(PostStatus.UNSPECIFIED)).toBeNull();
		expect(postPublishToggleTarget(99 as PostStatus)).toBeNull();
	});

	it("沒有任何輸入吐得出草稿（賣家回不到未發布）", () => {
		for (const input of [
			PostStatus.DRAFT,
			PostStatus.PUBLISHED,
			PostStatus.UNPUBLISHED,
			undefined,
			PostStatus.UNSPECIFIED,
			99 as PostStatus,
		]) {
			expect(postPublishToggleTarget(input)).not.toBe(PostStatus.DRAFT);
		}
	});
});

describe("isExpandingPublishTarget", () => {
	it("發布是擴張型", () => {
		expect(isExpandingPublishTarget(PostStatus.PUBLISHED)).toBe(true);
	});
	it("下架是收縮型", () => {
		expect(isExpandingPublishTarget(PostStatus.UNPUBLISHED)).toBe(false);
	});
});
