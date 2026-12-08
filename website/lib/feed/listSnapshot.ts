import type { PostListItem } from "@/lib/api/openapi-types";
import { LOCAL_PRIVATE_KEYS } from "@/lib/auth/local-private-keys";

export type FeedListSnapshotTab = "recommend" | "follow" | "nearby";
export type FeedListSnapshotFilterMode = "all" | "followed";

export interface FeedListSnapshot {
	key: string;
	posts: PostListItem[];
	page: number;

	nextPageToken: string;
	done: boolean;
	scrollY: number;
	activeTab: FeedListSnapshotTab;
	filterMode: FeedListSnapshotFilterMode;

	savedAt?: number;
}

const STORAGE_KEY = LOCAL_PRIVATE_KEYS.feedListSnapshot.key;
const RESTORE_WINDOW_MS = 5 * 60 * 1000;

function readStoredFeedListSnapshot(key: string): FeedListSnapshot | null {
	try {
		const raw = window.sessionStorage.getItem(STORAGE_KEY);
		if (!raw) return null;
		const snapshot = JSON.parse(raw) as FeedListSnapshot;
		if (snapshot.key !== key) return null;
		if (Date.now() - (snapshot.savedAt ?? 0) > RESTORE_WINDOW_MS) return null;
		if (!Array.isArray(snapshot.posts) || snapshot.posts.length === 0) {
			return null;
		}
		if (typeof snapshot.nextPageToken !== "string") return null;
		if (!["recommend", "follow", "nearby"].includes(snapshot.activeTab)) {
			return null;
		}
		if (!["all", "followed"].includes(snapshot.filterMode)) return null;
		return snapshot;
	} catch {
		return null;
	}
}

export function saveFeedListSnapshot(snapshot: FeedListSnapshot): void {
	try {
		window.sessionStorage.setItem(
			STORAGE_KEY,
			JSON.stringify({ ...snapshot, savedAt: Date.now() }),
		);
	} catch {}
}

export function peekFeedListSnapshot(key: string): FeedListSnapshot | null {
	return readStoredFeedListSnapshot(key);
}

export function feedListSnapshotForInitialRender(
	hydrationSafeClientRender: boolean,
	readSnapshot: () => FeedListSnapshot | null,
): FeedListSnapshot | null {
	return hydrationSafeClientRender ? readSnapshot() : null;
}

export function takeFeedListSnapshot(key: string): FeedListSnapshot | null {
	const snapshot = readStoredFeedListSnapshot(key);
	try {
		window.sessionStorage.removeItem(STORAGE_KEY);
	} catch {}
	return snapshot;
}
