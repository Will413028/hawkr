import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	ActorKind,
	PostProductSchema,
	PostSchema,
} from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import { MoneyError } from "@hawkr/api/proto/money";
import { beforeEach, describe, expect, it, vi } from "vitest";

const publicRpc = vi.hoisted(() => ({
	listPosts: vi.fn(),
	suggestTrendingPosts: vi.fn(),
	suggestTags: vi.fn(),
	suggestTrendingTags: vi.fn(),
}));
const viewerRpc = vi.hoisted(() => ({
	listPosts: vi.fn(),
	getPost: vi.fn(),
	recordPostView: vi.fn(),
}));

vi.mock("../connect/social", () => ({
	socialPublicClient: () => publicRpc,
	socialViewerClient: () => viewerRpc,
	socialAppClient: () => ({}),
}));

import {
	FALLBACK_POST_IMAGE,
	fetchPostsPage,
	fetchPostViewerState,
	fetchTrendingPosts,
	postToDetail,
	postToListItem,
	recordPostView,
} from "./repo";

beforeEach(() => {
	for (const fn of [...Object.values(publicRpc), ...Object.values(viewerRpc)]) {
		fn.mockReset();
	}
});

function wirePost(id: string) {
	return create(PostSchema, {
		id,
		body: "內文",
		store: { id: "7", storeCode: "shop7", name: "店" },
		hashtags: [{ name: "tea", display: "Tea" }],
		likeCount: BigInt(4),
		commentCount: BigInt(2),
		viewCount: BigInt(9),
		shareCount: BigInt(1),
		viewerLiked: true,
		publishTime: timestampFromDate(new Date("2026-11-01T00:00:00Z")),
		etag: "e1",
	});
}

describe("post mapping", () => {
	it("maps counts from int64 and the viewer's like", () => {
		expect(postToListItem(wirePost("p-1"))).toMatchObject({
			id: "p-1",
			sellerId: "7",
			storeCode: "shop7",
			sellerName: "店",
			content: "內文",
			tags: ["Tea"],
			likeCount: 4,
			commentCount: 2,
			viewCount: 9,
			shareCount: 1,
			isLiked: true,
			createdAt: Date.parse("2026-11-01T00:00:00Z") / 1000,
			imageKeys: [FALLBACK_POST_IMAGE],
		});
	});

	it("carries the server's viewer state, and none for an anonymous read", () => {
		const anonymous = wirePost("p-1");
		expect(postToListItem(anonymous).viewer).toBeUndefined();
		expect(postToDetail(anonymous).viewer).toBeUndefined();

		const asStore = wirePost("p-2");
		asStore.viewerCanComment = true;
		asStore.viewerActor = {
			kind: ActorKind.STORE,
			id: "7",
			name: " 小店 ",
			avatar: { uriTemplate: "https://media.example.test/s/7/{preset}.jpg" },
		} as never;
		const viewer = {
			canComment: true,
			actor: {
				kind: "store",
				id: "7",
				name: "小店",
				avatarKey: "https://media.example.test/s/7/avatar.jpg",
			},
		};
		expect(postToListItem(asStore).viewer).toEqual(viewer);
		expect(postToDetail(asStore).viewer).toEqual(viewer);
	});

	it("a blocked buyer keeps the identity but cannot comment", () => {
		const blocked = wirePost("p-3");
		blocked.viewerCanComment = false;
		blocked.viewerActor = { kind: ActorKind.BUYER, id: "9" } as never;
		expect(postToListItem(blocked).viewer).toEqual({
			canComment: false,
			actor: { kind: "buyer", id: "9" },
		});
	});

	it("the card and the detail show the server's product summary", () => {
		const post = wirePost("p-1");
		post.productId = "88";
		post.product = create(PostProductSchema, {
			id: "88",
			name: "烏龍茶",
			minPrice: { currencyCode: "TWD", units: BigInt(1200) },
			maxPrice: { currencyCode: "TWD", units: BigInt(1500) },
			available: true,
			image: { uriTemplate: "https://media.example.test/p/88/{preset}.jpg" },
		});
		const product = {
			id: "88",
			name: "烏龍茶",
			price: "NT$ 1,200 – 1,500",
			imageKey: "https://media.example.test/p/88/thumb.jpg",
		};
		expect(postToListItem(post).product).toEqual(product);
		expect(postToDetail(post)).toMatchObject({
			products: [product],
			productId: "88",
		});
	});

	it("refuses a product min price in a currency it cannot show as TWD", () => {
		const post = wirePost("p-1");
		post.productId = "88";
		post.product = create(PostProductSchema, {
			id: "88",
			minPrice: { currencyCode: "USD", units: BigInt(5) },
			maxPrice: { currencyCode: "TWD", units: BigInt(5) },
		});
		expect(() => postToListItem(post)).toThrow(MoneyError);
	});

	it("refuses a product max price in a currency it cannot show as TWD", () => {
		const post = wirePost("p-1");
		post.productId = "88";
		post.product = create(PostProductSchema, {
			id: "88",
			minPrice: { currencyCode: "TWD", units: BigInt(5) },
			maxPrice: { currencyCode: "USD", units: BigInt(5) },
		});
		expect(() => postToListItem(post)).toThrow(MoneyError);
	});

	it("an unavailable product (summary unset) leaves the card without a product but keeps the id", () => {
		const post = wirePost("p-1");
		post.productId = "88";
		expect(postToListItem(post).product).toBeNull();
		expect(postToDetail(post)).toMatchObject({
			products: [],
			productId: "88",
		});
	});
});

describe("feed pages (page_token, no totals)", () => {
	it("anonymous reads use the public client and pass the token through", async () => {
		publicRpc.listPosts.mockResolvedValue({
			posts: [wirePost("p-1")],
			nextPageToken: "next",
		});
		const page = await fetchPostsPage({ pageToken: "cur", pageSize: 5 });
		expect(publicRpc.listPosts).toHaveBeenCalledWith(
			{ pageSize: 5, pageToken: "cur" },
			{ signal: undefined },
		);
		expect(viewerRpc.listPosts).not.toHaveBeenCalled();
		expect(page.nextPageToken).toBe("next");
		expect(page.records.map((r) => r.id)).toEqual(["p-1"]);
		expect("total" in page).toBe(false);
	});

	it("viewer reads use the cookie-carrying client, never the shared one", async () => {
		viewerRpc.listPosts.mockResolvedValue({ posts: [], nextPageToken: "" });
		await fetchPostsPage({ viewer: true });
		expect(viewerRpc.listPosts).toHaveBeenCalledOnce();
		expect(publicRpc.listPosts).not.toHaveBeenCalled();
	});

	it("filters by store or by tag, and refuses both together", async () => {
		publicRpc.listPosts.mockResolvedValue({ posts: [], nextPageToken: "" });
		await fetchPostsPage({ storeId: "7" });
		await fetchPostsPage({ tag: "#Tea" });
		expect(publicRpc.listPosts.mock.calls.map(([req]) => req)).toEqual([
			{ pageSize: 12, pageToken: "", storeId: "7" },
			{ pageSize: 12, pageToken: "", hashtag: "Tea" },
		]);
		await expect(
			fetchPostsPage({ storeId: "7", tag: "Tea" }),
		).rejects.toThrow();
	});

	it("strict reads throw; the default degrades to an empty last page", async () => {
		publicRpc.listPosts.mockRejectedValue(new Error("down"));
		await expect(fetchPostsPage({ strict: true })).rejects.toThrow("down");
		expect(await fetchPostsPage()).toEqual({
			records: [],
			nextPageToken: "",
			pageSize: 12,
		});
	});
});

describe("single post page and weekly topic", () => {
	it("records a view for the opened post", async () => {
		viewerRpc.recordPostView.mockResolvedValue({});
		await recordPostView("p-1");
		expect(viewerRpc.recordPostView).toHaveBeenCalledExactlyOnceWith({
			postId: "p-1",
		});
	});

	it("a failed view beacon never breaks the page", async () => {
		viewerRpc.recordPostView.mockRejectedValue(new Error("429"));
		await expect(recordPostView("p-1")).resolves.toBeUndefined();
	});

	it("the weekly topic is the server's ranking, not a client re-sort", async () => {
		publicRpc.suggestTrendingPosts.mockResolvedValue({
			posts: [wirePost("low"), wirePost("high")],
		});
		const posts = await fetchTrendingPosts(5);
		expect(publicRpc.suggestTrendingPosts).toHaveBeenCalledWith(
			{ maxResults: 5 },
			{ signal: undefined },
		);
		expect(posts.map((p) => p.id)).toEqual(["low", "high"]);
	});
});

describe("fetchPostViewerState", () => {
	it("reads the single post as the viewer and returns the permission and identity", async () => {
		const post = wirePost("p-1");
		post.viewerCanComment = true;
		post.viewerActor = {
			kind: ActorKind.STORE,
			id: "7",
			name: "小店",
		} as never;
		viewerRpc.getPost.mockResolvedValue({ post });
		await expect(fetchPostViewerState("p-1")).resolves.toEqual({
			canComment: true,
			actor: { kind: "store", id: "7", name: "小店" },
		});
		expect(viewerRpc.getPost).toHaveBeenCalledWith(
			{ postId: "p-1" },
			{ signal: undefined },
		);
		expect(publicRpc.listPosts).not.toHaveBeenCalled();
	});

	it("maps the same fields as the viewer carried on a read post (one mapping)", async () => {
		const post = wirePost("p-1");
		post.viewerCanComment = true;
		post.viewerActor = {
			kind: ActorKind.BUYER,
			id: "9",
			name: "  小明  ",
		} as never;
		viewerRpc.getPost.mockResolvedValue({ post });
		await expect(fetchPostViewerState("p-1")).resolves.toEqual(
			postToListItem(post).viewer,
		);
		expect(postToListItem(post).viewer?.actor?.name).toBe("小明");
	});

	it("a guest read has nobody commenting", async () => {
		viewerRpc.getPost.mockResolvedValue({ post: wirePost("p-1") });
		await expect(fetchPostViewerState("p-1")).resolves.toEqual({
			canComment: false,
		});
	});
});
