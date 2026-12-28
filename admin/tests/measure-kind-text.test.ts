import assert from "node:assert/strict";
import test from "node:test";
import { MeasureKind } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { ReviewQueueItemKind } from "@hawkr/api/gen/hawkr/admin/reviewqueue/v1alpha1/review_queue_pb";
import { MeasureState } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { adminModerationMeasureKindLabel } from "@hawkr/ui-text/keys";
import { formatStaff } from "@hawkr/ui-text/zh-TW";
import {
	measureKindLabel,
	measureStateBadge,
} from "../src/app/admin/merchants/[id]/measure";
import { QUEUE_KIND_OPTIONS } from "../src/app/admin/queue/queue-item";

test("內容下架的種類文字就是目錄的文字", () => {
	const message = adminModerationMeasureKindLabel(MeasureKind.CONTENT_TAKEDOWN);
	assert.ok(message);
	assert.equal(
		measureKindLabel(MeasureKind.CONTENT_TAKEDOWN),
		formatStaff(message),
	);
	assert.equal(measureKindLabel(MeasureKind.CONTENT_TAKEDOWN), "內容下架");
});

test("每個有效的措施種類都取自目錄，UNSPECIFIED 是「未知」", () => {
	for (const kind of [
		MeasureKind.WARNING,
		MeasureKind.SUSPENSION,
		MeasureKind.TERMINATION,
		MeasureKind.CONTENT_TAKEDOWN,
	]) {
		const message = adminModerationMeasureKindLabel(kind);
		assert.ok(message, `目錄沒有種類 ${kind}`);
		assert.equal(measureKindLabel(kind), formatStaff(message));
	}
	assert.equal(measureKindLabel(MeasureKind.UNSPECIFIED), "未知");
});

test("內容下架的措施狀態文字取自目錄", () => {
	assert.notEqual(
		measureStateBadge(MeasureState.ACTIVE, MeasureKind.CONTENT_TAKEDOWN).label,
		"未知",
	);
});

test("待辦的篩選有社群檢舉案件的種類", () => {
	assert.ok(QUEUE_KIND_OPTIONS.includes(ReviewQueueItemKind.MODERATION_CASE));
});
