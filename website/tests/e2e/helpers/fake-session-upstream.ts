import http from "node:http";
import { SESSION_COOKIE_NAME } from "../../../lib/auth/session-cookie";
import {
	delegatedPublicStore,
	handleDelegation,
} from "./fake-delegation-upstream";
import {
	anonymousStorePosts,
	GET_STORE_PATH,
	getStoreAnswer,
	LIST_POSTS_PATH,
} from "./fake-social-fixtures";

export const GET_SESSION_PATH =
	"/hawkr.identity.v1alpha1.IdentityAppService/GetSession";
export const LIST_HOME_BLOCKS_PATH =
	"/hawkr.discovery.v1alpha1.DiscoveryPublicService/ListHomeBlocks";
export const LIST_CATEGORIES_PATH =
	"/hawkr.catalog.v1alpha1.CatalogPublicService/ListCategories";

export const GET_STORE_REVIEW_STATS_PATH =
	"/hawkr.review.v1alpha1.ReviewPublicService/GetStoreReviewStats";
export const LIST_STORE_REVIEWS_PATH =
	"/hawkr.review.v1alpha1.ReviewPublicService/ListStoreReviews";
export const LIST_CLAIMABLE_CAMPAIGNS_PATH =
	"/hawkr.coupon.v1alpha1.CouponPublicService/ListClaimableCampaigns";
export const STORE_REVIEW_COUNT = 200;

export const SESSION_VALUE_PREFIX = "e2e-session-";

export interface SessionIdentity {
	accountId: string;
	roles: ReadonlyArray<"buyer" | "seller">;
	suspended?: boolean;
	restricted?: boolean;
}

export function encodeSessionValue(identity: SessionIdentity): string {
	const payload = Buffer.from(
		JSON.stringify({
			accountId: identity.accountId,
			roles: identity.roles,
			suspended: identity.suspended,
			restricted: identity.restricted,
		}),
	).toString("base64url");
	return `${SESSION_VALUE_PREFIX}${payload}`;
}

export function decodeSessionValue(value: string): SessionIdentity | null {
	if (!value.startsWith(SESSION_VALUE_PREFIX)) return null;
	try {
		const parsed: unknown = JSON.parse(
			Buffer.from(
				value.slice(SESSION_VALUE_PREFIX.length),
				"base64url",
			).toString("utf8"),
		);
		if (typeof parsed !== "object" || parsed === null) return null;
		const { accountId, roles, suspended, restricted } = parsed as Record<
			string,
			unknown
		>;
		if (typeof accountId !== "string" || !accountId) return null;
		if (!Array.isArray(roles)) return null;
		return {
			accountId,
			roles: roles.filter(
				(role): role is "buyer" | "seller" =>
					role === "buyer" || role === "seller",
			),
			...(suspended === true ? { suspended } : {}),
			...(restricted === true ? { restricted } : {}),
		};
	} catch {
		return null;
	}
}

export function sessionJson(identity: SessionIdentity) {
	return {
		account: {
			id: identity.accountId,
			roles: identity.roles.includes("seller") ? ["ROLE_SELLER"] : [],
		},
		...(identity.suspended
			? {
					suspension: {
						suspendedAt: "2026-01-01T00:00:00Z",
						category: "POLICY_CATEGORY_SPAM",
						reason: "路由測試停權說明",
					},
				}
			: {}),
		...(identity.restricted
			? {
					restriction: {
						restrictedAt: "2026-01-01T00:00:00Z",
						category: "POLICY_CATEGORY_SPAM",
						reason: "路由測試受限說明",
					},
				}
			: {}),
	};
}

function sessionCookieValue(header: string | undefined): string | null {
	for (const part of (header ?? "").split(";")) {
		const [name, ...rest] = part.trim().split("=");
		if (name === SESSION_COOKIE_NAME) return rest.join("=");
	}
	return null;
}

export function createFakeSessionUpstream(): http.Server {
	return http.createServer((req, res) => {
		const url = new URL(req.url ?? "/", "http://upstream.invalid");
		if (url.pathname === "/healthz") {
			res.writeHead(200, { "content-type": "text/plain" }).end("ok");
			return;
		}
		if (handleDelegation(req, res, url.pathname)) return;
		if (url.pathname.endsWith(LIST_HOME_BLOCKS_PATH)) {
			res
				.writeHead(200, { "content-type": "application/json" })
				.end(JSON.stringify({ blocks: [], partial: false }));
			return;
		}
		if (url.pathname.endsWith(LIST_CATEGORIES_PATH)) {
			res
				.writeHead(200, { "content-type": "application/json" })
				.end(JSON.stringify({ categories: [] }));
			return;
		}
		if (url.pathname.endsWith(LIST_POSTS_PATH)) {
			let storeId: string | undefined;
			try {
				const raw = url.searchParams.get("message");
				const message = raw ? (JSON.parse(raw) as { storeId?: string }) : {};
				storeId = message.storeId || undefined;
			} catch {
				req.socket.destroy();
				return;
			}
			const posts = anonymousStorePosts(storeId);
			if (!posts) {
				req.socket.destroy();
				return;
			}
			res
				.writeHead(200, { "content-type": "application/json" })
				.end(JSON.stringify({ posts }));
			return;
		}
		if (url.pathname.endsWith(GET_STORE_REVIEW_STATS_PATH)) {
			res.writeHead(200, { "content-type": "application/json" }).end(
				JSON.stringify({
					count: STORE_REVIEW_COUNT,
					average: 4.5,
					distribution: [
						{ rating: 1, count: 0 },
						{ rating: 2, count: 0 },
						{ rating: 3, count: 0 },
						{ rating: 4, count: 100 },
						{ rating: 5, count: 100 },
					],
				}),
			);
			return;
		}
		if (url.pathname.endsWith(LIST_STORE_REVIEWS_PATH)) {
			res
				.writeHead(200, { "content-type": "application/json" })
				.end(JSON.stringify({ reviews: [], nextPageToken: "" }));
			return;
		}
		if (url.pathname.endsWith(LIST_CLAIMABLE_CAMPAIGNS_PATH)) {
			res
				.writeHead(200, { "content-type": "application/json" })
				.end(JSON.stringify({ campaigns: [], nextPageToken: "" }));
			return;
		}
		if (url.pathname.endsWith(GET_STORE_PATH)) {
			let storeCode: string | undefined;
			try {
				const raw = url.searchParams.get("message");
				const message = raw ? (JSON.parse(raw) as { storeCode?: string }) : {};
				storeCode = message.storeCode || undefined;
			} catch {
				req.socket.destroy();
				return;
			}
			const delegated = delegatedPublicStore(storeCode);
			if (delegated) {
				res
					.writeHead(200, { "content-type": "application/json" })
					.end(JSON.stringify(delegated));
				return;
			}
			const store = getStoreAnswer(storeCode);
			if (!store) {
				req.socket.destroy();
				return;
			}
			res
				.writeHead(store.status, { "content-type": "application/json" })
				.end(JSON.stringify(store.body));
			return;
		}
		if (!url.pathname.endsWith(GET_SESSION_PATH)) {
			req.socket.destroy();
			return;
		}
		const value = sessionCookieValue(req.headers.cookie);
		const identity = value === null ? null : decodeSessionValue(value);
		if (!identity) {
			res.writeHead(401, { "content-type": "application/json" }).end(
				JSON.stringify({
					code: "unauthenticated",
					message: "unauthenticated",
				}),
			);
			return;
		}
		res
			.writeHead(200, { "content-type": "application/json" })
			.end(JSON.stringify(sessionJson(identity)));
	});
}
