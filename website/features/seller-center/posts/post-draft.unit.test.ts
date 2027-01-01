import { PostStatus } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import { expect, test } from "vitest";

import { isPostDraft, isPostUnpublished } from "./PostDraftBadge";

test("publishStatus 是草稿時才回 true", () => {
	expectEqual(isPostDraft({ publishStatus: PostStatus.DRAFT }), true);
	expectEqual(isPostDraft({ publishStatus: PostStatus.PUBLISHED }), false);
	expectEqual(isPostDraft({ publishStatus: PostStatus.UNPUBLISHED }), false);
});

test("缺值不得推定成任何狀態", () => {
	expectEqual(isPostDraft({}), false);
	expectEqual(isPostDraft({ publishStatus: undefined }), false);
	expectEqual(isPostDraft({ publishStatus: PostStatus.UNSPECIFIED }), false);
});

test("已下架是獨立述詞，不與草稿混用", () => {
	expectEqual(
		isPostUnpublished({ publishStatus: PostStatus.UNPUBLISHED }),
		true,
	);
	expectEqual(isPostUnpublished({ publishStatus: PostStatus.DRAFT }), false);
	expectEqual(
		isPostUnpublished({ publishStatus: PostStatus.PUBLISHED }),
		false,
	);
	expectEqual(isPostUnpublished({}), false);
	expectEqual(
		isPostUnpublished({ publishStatus: PostStatus.UNSPECIFIED }),
		false,
	);
});

function expectEqual(actual: unknown, want: unknown) {
	expect(actual).toBe(want);
}
