import { timestampDate } from "@bufbuild/protobuf/wkt";
import type {
	ChatContextMessage,
	ChatSnapshot,
	ReportedContentSnapshot,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { chatPreviewErased, chatPreviewHidden } from "@hawkr/ui-text/keys";
import { formatStaff } from "@hawkr/ui-text/zh-TW";
import { formatDateTimeShort } from "@/lib/format";
import { unknownText } from "@/lib/ui-text";

export interface SnapshotField {
	label: string;
	value: string;
}

export interface SnapshotView {
	title: string;
	fields: SnapshotField[];

	context: ContextLine[];
}

export interface ContextLine {
	seq: string;
	time: string;
	text: string;
	tombstone: boolean;

	reported: boolean;
}

export function timeText(
	value: Parameters<typeof timestampDate>[0] | undefined,
): string {
	return value ? formatDateTimeShort(timestampDate(value)) : "-";
}

function dash(value: string): string {
	return value === "" ? "-" : value;
}

function authorKindText(kind: string): string {
	switch (kind) {
		case "BUYER":
			return "買家";
		case "STORE":
			return "店家";
		default:
			return unknownText();
	}
}

function assets(ids: readonly string[]): SnapshotField {
	return { label: "附件", value: ids.length === 0 ? "-" : ids.join("、") };
}

export function contextLine(message: ChatContextMessage): ContextLine {
	const sender = `${authorKindText(message.senderKind)} ${message.senderId}`;
	const base = {
		seq: message.seq.toString(),
		time: timeText(message.sendTime),
		reported: false,
	};
	if (message.erased) {
		return {
			...base,
			text: `${sender}：（${formatStaff(chatPreviewErased())}）`,
			tombstone: true,
		};
	}
	if (message.hidden) {
		return {
			...base,
			text: `${sender}：（${formatStaff(chatPreviewHidden())}）`,
			tombstone: true,
		};
	}
	const attachments =
		message.assetIds.length > 0
			? `（附件：${message.assetIds.join("、")}）`
			: "";
	return {
		...base,
		text: `${sender}：${message.body}${attachments}`,
		tombstone: false,
	};
}

function chatTimeline(chat: ChatSnapshot): ContextLine[] {
	const attachments =
		chat.assetIds.length > 0 ? `（附件：${chat.assetIds.join("、")}）` : "";
	const reported: ContextLine = {
		seq: chat.seq.toString(),
		time: timeText(chat.authoredTime),
		text: `${authorKindText(chat.authorKind)} ${chat.authorId}：${chat.body}${attachments}`,
		tombstone: false,
		reported: true,
	};
	const lines = chat.context.map((m) => ({
		line: contextLine(m),
		seq: m.seq,
	}));
	const all = [...lines, { line: reported, seq: chat.seq }];
	all.sort((x, y) => (x.seq < y.seq ? -1 : x.seq > y.seq ? 1 : 0));
	return all.map((x) => x.line);
}

export function snapshotView(
	snapshot: ReportedContentSnapshot | undefined,
): SnapshotView | undefined {
	const content = snapshot?.content;
	switch (content?.case) {
		case "social":
			return {
				title: "社群內容",
				context: [],
				fields: [
					{
						label: "作者",
						value: `${authorKindText(content.value.authorKind)} ${content.value.authorId}`,
					},
					{ label: "內容", value: dash(content.value.body) },
					assets(content.value.assetIds),
					{ label: "發表時間", value: timeText(content.value.authoredTime) },
				],
			};
		case "buyer":
			return {
				title: "買家檔案",
				context: [],
				fields: [
					{ label: "顯示名稱", value: dash(content.value.displayName) },
					{ label: "頭像", value: dash(content.value.avatarAssetId) },
				],
			};
		case "review":
			return {
				title: "評價",
				context: [],
				fields: [
					{ label: "作者（買家）", value: content.value.authorId },
					{ label: "店家", value: content.value.storeId },
					{ label: "商品", value: dash(content.value.productId) },
					{ label: "評分", value: content.value.rating.toString() },
					{ label: "內容", value: dash(content.value.body) },
					assets(content.value.assetIds),
					{ label: "發表時間", value: timeText(content.value.authoredTime) },
					{ label: "店家回覆（上下文）", value: dash(content.value.replyBody) },
				],
			};
		case "reviewReply":
			return {
				title: "評價回覆",
				context: [],
				fields: [
					{ label: "作者（店家）", value: content.value.storeId },
					{ label: "評價", value: content.value.reviewId },
					{ label: "評價的買家", value: content.value.reviewerId },
					{ label: "內容", value: dash(content.value.body) },
					{ label: "發表時間", value: timeText(content.value.authoredTime) },
				],
			};
		case "chat":
			return {
				title: "聊天訊息",
				fields: [
					{
						label: "寄件方",
						value: `${authorKindText(content.value.authorKind)} ${content.value.authorId}`,
					},
					{ label: "對話", value: content.value.conversationId },
					{ label: "序號", value: content.value.seq.toString() },
					{ label: "內容", value: dash(content.value.body) },
					assets(content.value.assetIds),
					{ label: "發送時間", value: timeText(content.value.authoredTime) },
				],
				context: chatTimeline(content.value),
			};
		default:
			return undefined;
	}
}
