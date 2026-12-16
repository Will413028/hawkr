import { Code, ConnectError } from "@connectrpc/connect";
import { socialPublicClient } from "@/lib/connect/social";
import { defaultLocale } from "@/lib/intl/locales";
import { createPresentMemo } from "@/lib/seller/storefront-guard";
import { canonicalThreadId } from "./thread-id";

const THREAD_PATH = /^\/sellers\/([^/]+)\/messages\/([^/]+)\/?$/;

const LOOKUP_TIMEOUT_MS = 1_500;
const MEMO_KEY_SEP = ":";

const presentMemo = createPresentMemo<true>();

export function __resetForumThreadMemoForTest(): void {
	presentMemo.clear();
}

export type ForumThreadLookup =
	| { kind: "present" }
	| { kind: "absent" }
	| { kind: "unknown" };

export function parseThreadPath(
	pathname: string,
): { sellerId: string; threadId: string } | null {
	const match = THREAD_PATH.exec(pathname);
	return match ? { sellerId: match[1], threadId: match[2] } : null;
}

export async function lookupForumThread(
	storeId: string,
	threadId: string,
	visitorIp?: string | null,
): Promise<ForumThreadLookup> {
	const key = `${storeId}${MEMO_KEY_SEP}${threadId}`;
	if (presentMemo.get(key)) return { kind: "present" };
	try {
		await socialPublicClient({
			locale: defaultLocale,
			visitorIp: visitorIp ?? undefined,
		}).getForumThread(
			{ storeId, threadId, pageSize: 1 },
			{ timeoutMs: LOOKUP_TIMEOUT_MS },
		);
	} catch (err) {
		const code = ConnectError.from(err).code;
		if (code === Code.NotFound || code === Code.InvalidArgument) {
			presentMemo.delete(key);
			return { kind: "absent" };
		}
		return { kind: "unknown" };
	}
	presentMemo.set(key, true);
	return { kind: "present" };
}

export function canonicalThreadPath(pathname: string): string | null {
	const parsed = parseThreadPath(pathname);
	if (!parsed) return null;
	const threadId = canonicalThreadId(parsed.threadId);
	if (!threadId || threadId === parsed.threadId) return null;
	return `/sellers/${parsed.sellerId}/messages/${threadId}`;
}

export async function isMissingForumThread(
	pathname: string,
	storeId: string | null | undefined,
	lookup: (
		storeId: string,
		threadId: string,
	) => Promise<ForumThreadLookup> = lookupForumThread,
): Promise<boolean> {
	const parsed = parseThreadPath(pathname);
	if (!parsed) return false;
	const threadId = canonicalThreadId(parsed.threadId);
	if (!threadId) return true;
	if (!storeId) return false;
	return (await lookup(storeId, threadId)).kind === "absent";
}
