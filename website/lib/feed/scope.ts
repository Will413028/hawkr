import { normalizePostTag } from "@/lib/posts/tags";

export interface FeedScope {
	sellerId: string;

	hashtag: string;
	topic: string;
	postId: string;
}

export function feedScopeOf(params: URLSearchParams): FeedScope {
	const sellerId = params.get("sellerId") || params.get("seller") || "";
	return {
		sellerId,
		hashtag: sellerId ? "" : normalizePostTag(params.get("hashtag") || ""),
		topic: params.get("topic") || "",
		postId: params.get("post") || "",
	};
}
