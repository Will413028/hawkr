export const CANARY_TAG = "canary:freshness";

export const CANARY_PATH = "/sentinel";

export const CANARY_TTL_SECONDS = 3_600;

export type SentinelEntry = {
	generatedAt: number;

	buildId: string;
};

export type SentinelBody = SentinelEntry & {
	tag: string;

	servedAt: number;

	ageMs: number;
};

export function buildSentinelEntry(
	generatedAt: number,
	buildId: string | undefined,
): SentinelEntry {
	return { generatedAt, buildId: buildId || "unknown" };
}

export function buildSentinelBody(
	entry: SentinelEntry,
	servedAt: number,
): SentinelBody {
	return {
		...entry,
		tag: CANARY_TAG,
		servedAt,
		ageMs: Math.max(0, servedAt - entry.generatedAt),
	};
}

export const SENTINEL_RESPONSE_HEADERS = {
	"cache-control": "private, no-store",
	"x-robots-tag": "noindex, nofollow",
	"x-content-type-options": "nosniff",
} as const;
