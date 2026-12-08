import { timingSafeEqual } from "node:crypto";
import { PUBLIC_CACHE_TAGS } from "@/lib/seo/tags";

export type RevalidateParseResult =
	| {
			ok: true;
			status: 200;
			tags: string[];
			eventId?: string;
	  }
	| {
			ok: false;
			status: 401 | 400;
			error:
				| "unauthorized"
				| "no tags"
				| "too many tags"
				| "invalid tag"
				| "invalid event id";
	  };

export const IMMEDIATE_PROFILE = { expire: 0 } as const;
export const DEFERRED_PROFILE = "max" as const;

export type RevalidationProfile =
	| typeof IMMEDIATE_PROFILE
	| typeof DEFERRED_PROFILE;

export const MAX_REVALIDATION_TAGS = 128;
export const MAX_REVALIDATION_TAG_LENGTH = 256;
export const MAX_REVALIDATION_BODY_BYTES = 64 * 1024;

const STATIC_PUBLIC_TAGS = new Set<string>([
	...Object.values(PUBLIC_CACHE_TAGS),
]);
const ENTITY_TAG =
	/^(?:product|seller|post|category|hashtag):[A-Za-z0-9][A-Za-z0-9._-]{0,127}$/;
const EVENT_ID = /^[\x21-\x7E]{1,128}$/;

const PRODUCT_AGGREGATE_TAGS = [
	PUBLIC_CACHE_TAGS.products,
	PUBLIC_CACHE_TAGS.posts,
] as const;
const SELLER_AGGREGATE_TAGS = [
	PUBLIC_CACHE_TAGS.sellers,
	PUBLIC_CACHE_TAGS.products,
	PUBLIC_CACHE_TAGS.posts,
] as const;

function secretsMatch(a: string, b: string): boolean {
	const ba = Buffer.from(a);
	const bb = Buffer.from(b);
	return ba.length === bb.length && timingSafeEqual(ba, bb);
}

export function isRevalidationSecretAuthorized(
	secretHeader: string | null,
	expectedSecret: string | undefined,
): boolean {
	return Boolean(
		expectedSecret &&
			secretHeader &&
			secretsMatch(secretHeader, expectedSecret),
	);
}

export function isAllowedRevalidationTag(tag: string): boolean {
	return (
		(tag.length <= MAX_REVALIDATION_TAG_LENGTH &&
			STATIC_PUBLIC_TAGS.has(tag)) ||
		ENTITY_TAG.test(tag)
	);
}

function expandAggregateTags(tags: string[]): string[] {
	const expanded = [...tags];
	const seen = new Set(tags);
	const append = (values: readonly string[]) => {
		for (const value of values) {
			if (seen.has(value)) continue;
			seen.add(value);
			expanded.push(value);
		}
	};
	for (const tag of tags) {
		if (tag.startsWith("product:")) {
			append(PRODUCT_AGGREGATE_TAGS);
		} else if (tag.startsWith("seller:")) {
			append(SELLER_AGGREGATE_TAGS);
		} else if (tag.startsWith("post:")) {
			append([PUBLIC_CACHE_TAGS.posts]);
		} else if (tag.startsWith("hashtag:")) {
			append([PUBLIC_CACHE_TAGS.hashtags]);
		} else if (tag.startsWith("category:")) {
			append([PUBLIC_CACHE_TAGS.categories]);
		}
	}
	return expanded;
}

export function parseRevalidateRequest(
	secretHeader: string | null,
	body: unknown,
	expectedSecret: string | undefined,
): RevalidateParseResult {
	if (!isRevalidationSecretAuthorized(secretHeader, expectedSecret)) {
		return { ok: false, status: 401, error: "unauthorized" };
	}
	const payload = body as {
		tags?: unknown;
		eventId?: unknown;
		event_id?: unknown;
	} | null;
	const raw = payload?.tags;
	if (!Array.isArray(raw) || raw.length === 0) {
		return { ok: false, status: 400, error: "no tags" };
	}
	if (raw.length > MAX_REVALIDATION_TAGS) {
		return { ok: false, status: 400, error: "too many tags" };
	}

	const tags: string[] = [];
	const seen = new Set<string>();
	for (const candidate of raw) {
		if (
			typeof candidate !== "string" ||
			candidate.length === 0 ||
			!isAllowedRevalidationTag(candidate)
		) {
			return { ok: false, status: 400, error: "invalid tag" };
		}
		if (!seen.has(candidate)) {
			seen.add(candidate);
			tags.push(candidate);
		}
	}

	const camelEventId = payload?.eventId;
	const snakeEventId = payload?.event_id;
	if (
		camelEventId !== undefined &&
		snakeEventId !== undefined &&
		camelEventId !== snakeEventId
	) {
		return { ok: false, status: 400, error: "invalid event id" };
	}
	const eventId = camelEventId ?? snakeEventId;
	if (
		eventId !== undefined &&
		(typeof eventId !== "string" || !EVENT_ID.test(eventId))
	) {
		return { ok: false, status: 400, error: "invalid event id" };
	}

	return {
		ok: true,
		status: 200,
		tags: expandAggregateTags(tags),
		...(eventId === undefined ? {} : { eventId }),
	};
}

export function revalidationProfileFor(tag: string): RevalidationProfile {
	return ENTITY_TAG.test(tag) ? IMMEDIATE_PROFILE : DEFERRED_PROFILE;
}

export function applyRevalidation(
	tags: string[],
	revalidate: (tag: string, profile: RevalidationProfile) => void,
): void {
	for (const tag of tags) {
		revalidate(tag, revalidationProfileFor(tag));
	}
}
