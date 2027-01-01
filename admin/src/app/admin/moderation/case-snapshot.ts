import { timestampDate } from "@bufbuild/protobuf/wkt";
import type {
	EvidenceBlock,
	EvidenceSku,
} from "@hawkr/api/gen/hawkr/admin/catalog/v1alpha1/catalog_pb";
import type { EvidenceImage } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import type {
	ChatContextMessage,
	ChatSnapshot,
	ProductSnapshot,
	ReportedContentSnapshot,
	StoreSnapshot,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { formatMoney } from "@hawkr/api/proto/money";
import { chatPreviewErased, chatPreviewHidden } from "@hawkr/ui-text/keys";
import { formatStaff } from "@hawkr/ui-text/zh-TW";
import { formatDateTimeShort } from "@/lib/format";
import { unknownText } from "@/lib/ui-text";

export type SnapshotPart = string | readonly EvidenceImage[];

export interface SnapshotParty {
	kind: "store" | "buyer";
	id: string;
}

export interface SnapshotField {
	label: string;
	value: string;
	party?: SnapshotParty;
	parts?: readonly SnapshotPart[];
}

export interface SnapshotView {
	title: string;
	fields: SnapshotField[];

	context: ContextLine[];
}

export interface ContextLine {
	seq: string;
	time: string;
	sender?: { kindText: string; party?: SnapshotParty };
	text: string;
	images: readonly EvidenceImage[];
	tombstone: boolean;

	reported: boolean;
}

export function timeText(
	value: Parameters<typeof timestampDate>[0] | undefined,
): string {
	return value ? formatDateTimeShort(timestampDate(value)) : "-";
}

function priceRange(
	min: Parameters<typeof formatMoney>[0] | undefined,
	max: Parameters<typeof formatMoney>[0] | undefined,
): string {
	if (!min || !max) return "-";
	const low = formatMoney(min);
	const high = formatMoney(max);
	return low === high ? low : `${low} – ${high}`;
}

function blockText(block: EvidenceBlock): string {
	const content = block.block;
	switch (content.case) {
		case "paragraph":
			return content.value;
		case "bulletList":
			return content.value.items.join("、");
		case "table":
			return content.value.rows.map((row) => row.cells.join(" | ")).join("\n");
		default:
			return unknownText();
	}
}

function descriptionField(
	blocks: readonly EvidenceBlock[],
	images: readonly EvidenceImage[],
): SnapshotField {
	const viewable = new Map(
		images.map((image) => [image.originalAssetId, image]),
	);
	const label = "商品描述";
	const parts: SnapshotPart[] = [];
	for (const block of blocks) {
		if (block.block.case === "image") {
			const image = viewable.get(block.block.value.originalAssetId);
			if (image) parts.push([image]);
			continue;
		}
		const text = blockText(block);
		const last = parts.at(-1);
		if (typeof last === "string") parts[parts.length - 1] = `${last}\n${text}`;
		else parts.push(text);
	}
	return parts.length === 0
		? { label, value: "-" }
		: { label, value: "", parts };
}

function imagesField(
	label: string,
	images: readonly (EvidenceImage | undefined)[],
): SnapshotField {
	const present = images.filter((image) => image !== undefined);
	return present.length === 0
		? { label, value: "-" }
		: { label, value: "", parts: [present] };
}

function skuText(sku: EvidenceSku): string {
	const name = [sku.option1, sku.option2].filter(Boolean).join("／") || "-";
	const price = sku.price ? formatMoney(sku.price) : "-";
	return sku.compareAtPrice
		? `${name}：${price}（原價 ${formatMoney(sku.compareAtPrice)}）`
		: `${name}：${price}`;
}

function productSnapshot({
	snapshot: product,
	gallery,
	descriptionImages,
}: ProductSnapshot): SnapshotView {
	if (!product) return { title: "商品", context: [], fields: [] };
	return {
		title: "商品",
		context: [],
		fields: [
			{ label: "商品名稱", value: dash(product.title) },
			{ label: "商品", value: product.productId },
			partyField("店家", "store", product.storeId),
			{ label: "類別 ID", value: dash(product.categoryId) },
			{ label: "價格", value: priceRange(product.minPrice, product.maxPrice) },
			imagesField("商品圖片", gallery),
			descriptionField(product.description, descriptionImages),
			{
				label: "規格",
				value: dash(
					product.axes
						.map((axis) => `${axis.name}：${axis.values.join("、")}`)
						.join("\n"),
				),
			},
			{ label: "品項", value: dash(product.skus.map(skuText).join("\n")) },
			{
				label: "標籤",
				value: dash(product.hashtags.map((tag) => tag.display).join("、")),
			},
		],
	};
}

function storeSnapshot(store: StoreSnapshot): SnapshotView {
	return {
		title: "店家",
		context: [],
		fields: [
			{ label: "店名", value: dash(store.storeName) },
			partyField("店家", "store", store.storeId),
			{ label: "簡介", value: dash(store.description) },
			{ label: "獎項", value: dash(store.prize) },
			{ label: "網站", value: dash(store.websiteUrl) },
			{
				label: "所在地",
				value: dash(
					[store.regionCode, store.administrativeArea, store.locality]
						.filter(Boolean)
						.join(" "),
				),
			},
			imagesField("標誌", [store.logo]),
			imagesField("封面", [store.cover]),
		],
	};
}

function dash(value: string): string {
	return value === "" ? "-" : value;
}

function partyField(
	label: string,
	kind: SnapshotParty["kind"],
	id: string,
	value = "",
): SnapshotField {
	return id
		? { label, value, party: { kind, id } }
		: { label, value: value || "-" };
}

function authorField(label: string, kind: string, id: string): SnapshotField {
	const { kindText, party } = senderOf(kind, id);
	return party
		? partyField(label, party.kind, id, kindText)
		: { label, value: kindText };
}

function senderOf(
	kind: string,
	id: string,
): NonNullable<ContextLine["sender"]> {
	const party =
		kind === "BUYER" || kind === "STORE"
			? { kind: kind === "BUYER" ? ("buyer" as const) : ("store" as const), id }
			: undefined;
	return { kindText: authorKindText(kind), party };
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

export function contextLine(message: ChatContextMessage): ContextLine {
	const base = {
		seq: message.seq.toString(),
		time: timeText(message.sendTime),
		sender: senderOf(message.senderKind, message.senderId),
		reported: false,
	};
	if (message.erased) {
		return {
			...base,
			text: `（${formatStaff(chatPreviewErased())}）`,
			images: [],
			tombstone: true,
		};
	}
	if (message.hidden) {
		return {
			...base,
			text: `（${formatStaff(chatPreviewHidden())}）`,
			images: [],
			tombstone: true,
		};
	}
	return {
		...base,
		text: message.body,
		images: message.images,
		tombstone: false,
	};
}

function chatTimeline(chat: ChatSnapshot): ContextLine[] {
	const reported: ContextLine = {
		seq: chat.seq.toString(),
		time: timeText(chat.authoredTime),
		sender: senderOf(chat.authorKind, chat.authorId),
		text: chat.body,
		images: chat.images,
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
					authorField("作者", content.value.authorKind, content.value.authorId),
					{ label: "內容", value: dash(content.value.body) },
					imagesField("附件", content.value.images),
					{ label: "發表時間", value: timeText(content.value.authoredTime) },
				],
			};
		case "buyer":
			return {
				title: "買家檔案",
				context: [],
				fields: [
					{ label: "顯示名稱", value: dash(content.value.displayName) },
					imagesField("頭像", [content.value.avatar]),
				],
			};
		case "review":
			return {
				title: "評價",
				context: [],
				fields: [
					partyField("作者（買家）", "buyer", content.value.authorId),
					partyField("店家", "store", content.value.storeId),
					{ label: "商品", value: dash(content.value.productId) },
					{ label: "評分", value: content.value.rating.toString() },
					{ label: "內容", value: dash(content.value.body) },
					imagesField("附件", content.value.images),
					{ label: "發表時間", value: timeText(content.value.authoredTime) },
					{ label: "店家回覆（上下文）", value: dash(content.value.replyBody) },
				],
			};
		case "reviewReply":
			return {
				title: "評價回覆",
				context: [],
				fields: [
					partyField("作者（店家）", "store", content.value.storeId),
					{ label: "評價", value: content.value.reviewId },
					partyField("評價的買家", "buyer", content.value.reviewerId),
					{ label: "內容", value: dash(content.value.body) },
					{ label: "發表時間", value: timeText(content.value.authoredTime) },
				],
			};
		case "chat":
			return {
				title: "聊天訊息",
				fields: [
					authorField(
						"寄件方",
						content.value.authorKind,
						content.value.authorId,
					),
					{ label: "對話", value: content.value.conversationId },
					{ label: "序號", value: content.value.seq.toString() },
					{ label: "內容", value: dash(content.value.body) },
					imagesField("附件", content.value.images),
					{ label: "發送時間", value: timeText(content.value.authoredTime) },
				],
				context: chatTimeline(content.value),
			};
		case "product":
			return productSnapshot(content.value);
		case "store":
			return storeSnapshot(content.value);
		default:
			return undefined;
	}
}
