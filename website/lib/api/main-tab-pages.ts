import type { PostsPage } from "@/lib/posts/repo";

type MainTabPageEnvelope<T> = {
	schemaVersion: "tab-page.v1";
	tab: "feed";
	data: T;
};

async function requestMainTabPage<T>(
	tab: "feed",
	pageToken: string,
	signal?: AbortSignal,
): Promise<T> {
	const response = await fetch(
		`/api/public/tab-bootstrap/v1/head?tab=${tab}&pageToken=${encodeURIComponent(pageToken)}`,
		{
			method: "GET",
			credentials: "omit",
			cache: "no-store",
			headers: { accept: "application/json" },
			signal,
		},
	);
	if (!response.ok) {
		throw new Error(`tab page refresh failed (${response.status})`);
	}
	const payload = (await response.json()) as MainTabPageEnvelope<T>;
	if (payload.schemaVersion !== "tab-page.v1" || payload.tab !== tab) {
		throw new Error("unsupported tab page schema");
	}
	return payload.data;
}

export function fetchCanonicalFeedPage(
	pageToken: string,
	signal?: AbortSignal,
): Promise<PostsPage> {
	return requestMainTabPage<PostsPage>("feed", pageToken, signal);
}
