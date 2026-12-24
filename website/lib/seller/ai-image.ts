import { Code, ConnectError } from "@connectrpc/connect";
import {
	classifyError,
	type DefaultErrorText,
	errorText,
	factsFromError,
	isNoResponse,
} from "@hawkr/api/connect/errors";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import {
	ImageAiAppService,
	AiStyleCategory as ProtoAiStyleCategory,
} from "@hawkr/api/gen/hawkr/imageai/v1alpha1/imageai_pb";
import { UserFacingError } from "@/lib/errors/user-facing-error";
import { messagesFor } from "@/lib/intl/config";
import type { AppLocale } from "@/lib/intl/locales";
import { imageAiAppClient } from "../connect/imageai";
import { imageUri } from "../media/image";
import { fitImageToLimit } from "./ai-image-downsize";

export interface AiImageStyle {
	id: string;
	label: string;
	prompt: string;

	thumbnailUrl?: string;
}

export interface AiStyleList {
	defaultPrompt: string;
	styles: AiImageStyle[];
	weeklyLimit?: number;
	weeklyUsage?: number;
}

export interface AiEnhanceResult {
	blob: Blob;
	weeklyLimit?: number;
	weeklyUsage?: number;
}

export class AiEnhanceError extends UserFacingError {
	readonly reason: ErrorReason | null;
	readonly retryable: boolean;
	constructor(
		message: string,
		reason: ErrorReason | null,
		retryable: boolean,
		options?: { cause?: unknown },
	) {
		super(message, options);
		this.name = "AiEnhanceError";
		this.reason = reason;
		this.retryable = retryable;
	}
}

export class AiQuotaExceededError extends AiEnhanceError {
	constructor(message: string, options?: { cause?: unknown }) {
		super(message, ErrorReason.IMAGE_QUOTA_EXCEEDED, false, options);
		this.name = "AiQuotaExceededError";
	}
}

const RETRYABLE_REASONS: ReadonlySet<ErrorReason> = new Set([
	ErrorReason.IMAGE_NOT_PRODUCED,
]);

export function toEnhanceError(
	caught: unknown,
	defaults: DefaultErrorText,
): AiEnhanceError {
	const err = ConnectError.from(caught);
	const message = errorText(err, defaults);
	const decision = classifyError(
		factsFromError(err, ImageAiAppService.method.transformImage),
	);
	const reason =
		decision.action === "reason" ? (decision.reason ?? null) : null;
	if (reason === ErrorReason.IMAGE_QUOTA_EXCEEDED) {
		return new AiQuotaExceededError(message, { cause: err });
	}
	const retryable =
		(reason !== null && RETRYABLE_REASONS.has(reason)) ||
		(reason === null && (err.code === Code.Unavailable || isNoResponse(err)));
	return new AiEnhanceError(message, reason, retryable, { cause: err });
}

const PRODUCT_STYLE_IDS = [
	"natural",
	"warm",
	"crisp",
	"giftbox",
	"documentary",
	"kitchen",
	"clean",
] as const;

function productStyles(locale: AppLocale): AiImageStyle[] {
	const copy = messagesFor(locale).content.aiImageStyles;
	return PRODUCT_STYLE_IDS.map((id) => ({ id, ...copy[id] }));
}

const AI_IMAGE_STYLES_POST: AiImageStyle[] = [
	{
		id: "post_japanese_poster",
		label: "日系排版海報風",
		prompt:
			"以高調映像風格優化這張照片，增強自然光線與溫暖奶油黃色調，營造日系雜誌報導感，保持人物或商品主體清晰。Enhance this photo with a Japanese high-key editorial style — warm natural light, soft creamy-yellow tones, and a clean magazine-report mood, while keeping the main subject sharp.",
	},
	{
		id: "post_mixed_collage",
		label: "混合媒體拼貼風",
		prompt:
			"以混合媒體拼貼風格優化這張照片，提升色彩飽和度與對比，加入復古膠卷顆粒質感，營造活潑、有層次的社群視覺氛圍，保持主體清晰可辨。Enhance this photo with a mixed-media collage mood — boosted saturation and contrast, subtle vintage film grain, and a lively layered social-media feel, while keeping the subject clearly recognizable.",
	},
	{
		id: "post_grid_minimal",
		label: "九宮格網格風",
		prompt:
			"以簡約網格美學優化這張照片，提升整體明亮度與通透感，柔化色調並降低雜訊，營造乾淨、輕盈的社群九宮格質感，保持構圖穩定。Enhance this photo with a clean grid-aesthetic look — brighter and airier overall tone, softened colors, reduced noise, for a tidy minimal social-feed feel while keeping the composition stable.",
	},
	{
		id: "post_event_pixel",
		label: "活動海報風",
		prompt:
			"以活動海報風格優化這張照片，強化黑白對比與銳利度，加入鮮明色塊氛圍與略帶復古螢幕質感的色調，營造吸睛、有活動宣傳感的視覺效果，保持主體清晰。Enhance this photo with a bold event-poster style — stronger black-and-white contrast and sharpness, punchy color-block mood with a subtle retro-screen tint, for an eye-catching promotional feel while keeping the subject clear.",
	},
];

export type AiStyleCategory = "product" | "post";

const AI_STYLE_THUMBNAIL = "/placeholders/ai-style.svg";

function resolveStyleThumbnail(backend?: string) {
	return backend || AI_STYLE_THUMBNAIL;
}

function withThumbnails(styles: AiImageStyle[]): AiImageStyle[] {
	return styles.map((s) => ({
		...s,
		thumbnailUrl: resolveStyleThumbnail(s.thumbnailUrl),
	}));
}

export function fallbackAiStyles(
	category: AiStyleCategory,
	locale: AppLocale,
): AiImageStyle[] {
	return withThumbnails(
		category === "product" ? productStyles(locale) : AI_IMAGE_STYLES_POST,
	);
}

const CATEGORY_TO_PROTO: Record<AiStyleCategory, ProtoAiStyleCategory> = {
	product: ProtoAiStyleCategory.PRODUCT,
	post: ProtoAiStyleCategory.POST,
};

export async function fetchAiStyles(
	category: AiStyleCategory,
	signal?: AbortSignal,
): Promise<AiStyleList> {
	const res = await imageAiAppClient().listAiStyles(
		{ category: CATEGORY_TO_PROTO[category] },
		{ signal },
	);
	const styles: AiImageStyle[] = res.styles
		.map((s) => ({
			id: s.id || s.name,
			label: s.label || s.name,
			prompt: s.prompt,
			thumbnailUrl: resolveStyleThumbnail(imageUri(s.thumbnail, "thumb")),
		}))
		.filter((s) => s.id && s.label && s.prompt);
	return {
		defaultPrompt: res.defaultPrompt,
		styles,
		weeklyLimit: res.weeklyLimit,
		weeklyUsage: res.weeklyUsage,
	};
}

const ENHANCE_TIMEOUT_MS = 180_000;

export async function enhanceImage(
	image: Blob,
	opts: {
		prompt?: string;
		signal?: AbortSignal;
		defaults: DefaultErrorText;
	},
): Promise<AiEnhanceResult> {
	const prompt = opts.prompt?.trim() ?? "";
	try {
		const source = await fitImageToLimit(image);
		const res = await imageAiAppClient().transformImage(
			{
				imageData: new Uint8Array(await source.arrayBuffer()),
				mimeType: source.type || "image/jpeg",
				prompt,
			},
			{ signal: opts.signal, timeoutMs: ENHANCE_TIMEOUT_MS },
		);
		return {
			blob: new Blob([new Uint8Array(res.imageData)], {
				type: res.mimeType || "image/jpeg",
			}),
			weeklyLimit: res.weeklyLimit,
			weeklyUsage: res.weeklyUsage,
		};
	} catch (e) {
		if (opts.signal?.aborted) throw e;
		throw toEnhanceError(e, opts.defaults);
	}
}
