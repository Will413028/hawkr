import { PostStatus } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import { describe, expect, it, vi } from "vitest";
import { createOwnerPostApi, type OwnerPostClient } from "./owner";

const V4 =
	/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

function fakeClient() {
	const rpc = {
		createPost: vi.fn(async () => ({ post: { id: "p-new" } })),
		getMyPost: vi.fn(async () => ({ post: { id: "p-1", etag: "cur" } })),
		updatePost: vi.fn(async () => ({})),
		publishPost: vi.fn(async () => ({})),
		unpublishPost: vi.fn(async () => ({})),
		deletePost: vi.fn(async () => ({})),
		schedulePost: vi.fn(async () => ({})),
		cancelPostSchedule: vi.fn(async () => ({})),
		listMyPosts: vi.fn(async () => ({ posts: [] })),
		getStoreSocialSummary: vi.fn(async () => ({
			postCounts: [
				{ status: 1, count: BigInt(4), scheduledCount: BigInt(2) },
				{ status: 2, count: BigInt(5), scheduledCount: BigInt(0) },
				{ status: 3, count: BigInt(3), scheduledCount: BigInt(1) },
			],
		})),
	};
	return { rpc, api: createOwnerPostApi(rpc as unknown as OwnerPostClient) };
}

describe("owner post calls", () => {
	it.each([
		[{ kind: "publish" } as const, { case: "publishNow" }],
		[
			{ kind: "schedule", publishTime: new Date(1_790_000_000_000) } as const,
			{ case: "publishTime", value: { seconds: BigInt(1_790_000_000) } },
		],
		[{ kind: "draft" } as const, { case: undefined }],
	])(
		"create sends the release %o in one call with the caller's request id",
		async (release, wire) => {
			const { rpc, api } = fakeClient();
			const out = await api.create(
				{
					content: "今天採收",
					stagedToken: "stg",
					productId: "88",
					tags: ["#a"],
					release,
				},
				"request-1",
			);
			expect(out).toEqual({ id: "p-new" });
			const [req] = rpc.createPost.mock.calls[0] as unknown as [
				Record<string, unknown>,
			];
			expect(req).toMatchObject({
				body: "今天採收",
				imageStagedToken: "stg",
				productId: "88",
				hashtagInputs: ["#a"],
				release: wire,
				requestId: "request-1",
			});
			expect(rpc.schedulePost).not.toHaveBeenCalled();
			expect(rpc.publishPost).not.toHaveBeenCalled();
		},
	);

	it("reschedule and cancel send the loaded etag, and nothing is re-read", async () => {
		const { rpc, api } = fakeClient();
		await api.schedule("p-1", new Date(1_790_000_000_000), "row");
		await api.cancelSchedule("p-1", "row");
		expect(rpc.schedulePost).toHaveBeenCalledExactlyOnceWith({
			postId: "p-1",
			etag: "row",
			publishTime: expect.objectContaining({ seconds: BigInt(1_790_000_000) }),
			requestId: expect.stringMatching(V4),
		});
		expect(rpc.cancelPostSchedule).toHaveBeenCalledExactlyOnceWith({
			postId: "p-1",
			etag: "row",
			requestId: expect.stringMatching(V4),
		});
		expect(rpc.getMyPost).not.toHaveBeenCalled();
	});

	it.each([
		["all", {}],
		["published", { status: PostStatus.PUBLISHED }],
		["scheduled", { hasPendingSchedule: true }],
		["draft", { status: PostStatus.DRAFT, hasPendingSchedule: false }],
		[
			"unpublished",
			{ status: PostStatus.UNPUBLISHED, hasPendingSchedule: false },
		],
	] as const)(
		"the %s tab asks the server for exactly its posts",
		async (filter, query) => {
			const { rpc, api } = fakeClient();
			await api.list(50, filter, "p2");
			expect(rpc.listMyPosts).toHaveBeenCalledExactlyOnceWith({
				pageSize: 50,
				pageToken: "p2",
				...query,
			});
		},
	);

	it("deletes the given version and refuses to delete without one", async () => {
		const { rpc, api } = fakeClient();
		await expect(api.remove("p-1", undefined)).rejects.toThrow();
		expect(rpc.deletePost).not.toHaveBeenCalled();
		await api.remove("p-1", "e1");
		expect(rpc.deletePost).toHaveBeenCalledExactlyOnceWith(
			expect.objectContaining({ postId: "p-1", etag: "e1" }),
		);
	});

	it("removing the image lists it in the mask with no token", async () => {
		const { rpc, api } = fakeClient();
		await api.update("p-1", { content: "x", removeImage: true }, "e", "r");
		const [req] = rpc.updatePost.mock.calls[0] as unknown as [
			{ post: { imageStagedToken: string }; updateMask: { paths: string[] } },
		];
		expect(req.updateMask.paths).toEqual(["body", "image_staged_token"]);
		expect(req.post.imageStagedToken).toBe("");
	});

	it("update sends the etag the screen loaded, without re-reading, and masks only what changed", async () => {
		const { rpc, api } = fakeClient();
		await api.update("p-1", { content: "新內文" }, "loaded", "r");
		expect(rpc.getMyPost).not.toHaveBeenCalled();
		const [req] = rpc.updatePost.mock.calls[0] as unknown as [
			{ post: { etag: string; body: string }; updateMask: { paths: string[] } },
		];
		expect(req.post).toMatchObject({ etag: "loaded", body: "新內文" });
		expect(req.updateMask.paths).toEqual(["body"]);
		expect((req as unknown as { requestId: string }).requestId).toBe("r");
	});

	it("update with a new image and tags adds exactly those paths", async () => {
		const { rpc, api } = fakeClient();
		await api.update(
			"p-1",
			{
				content: "x",
				newStagedToken: "stg2",
				tags: ["t"],
				productId: "9",
			},
			"known",
			"r",
		);
		expect(rpc.getMyPost).not.toHaveBeenCalled();
		const [req] = rpc.updatePost.mock.calls[0] as unknown as [
			{ updateMask: { paths: string[] } },
		];
		expect(req.updateMask.paths).toEqual([
			"body",
			"image_staged_token",
			"product_id",
			"hashtag_inputs",
		]);
	});

	it("publish and unpublish are separate calls carrying the etag", async () => {
		const { rpc, api } = fakeClient();
		await api.setPublished("p-1", true, "loaded");
		await api.setPublished("p-1", false, "given");
		expect(rpc.getMyPost).not.toHaveBeenCalled();
		expect(rpc.publishPost).toHaveBeenCalledExactlyOnceWith({
			postId: "p-1",
			etag: "loaded",
			requestId: expect.stringMatching(V4),
		});
		expect(rpc.unpublishPost).toHaveBeenCalledExactlyOnceWith({
			postId: "p-1",
			etag: "given",
			requestId: expect.stringMatching(V4),
		});
	});

	it("a write without a loaded etag fails instead of fetching a fresh one", async () => {
		const { rpc, api } = fakeClient();
		await expect(
			api.update("p-1", { content: "x" }, undefined, "r"),
		).rejects.toThrow("etag");
		await expect(api.setPublished("p-1", true, undefined)).rejects.toThrow(
			"etag",
		);
		expect(rpc.getMyPost).not.toHaveBeenCalled();
		expect(rpc.updatePost).not.toHaveBeenCalled();
		expect(rpc.publishPost).not.toHaveBeenCalled();
	});

	it("clearing the product puts product_id in the mask with no value; unchanged leaves it out", async () => {
		const { rpc, api } = fakeClient();
		await api.update("p-1", { content: "x", productId: null }, "e", "r");
		await api.update("p-1", { content: "x" }, "e", "r");
		const calls = rpc.updatePost.mock.calls as unknown as [
			{
				post: { productId: string };
				updateMask: { paths: string[] };
			},
		][];
		expect(calls[0][0].updateMask.paths).toContain("product_id");
		expect(calls[0][0].post.productId).toBeUndefined();
		expect(calls[1][0].updateMask.paths).not.toContain("product_id");
	});

	it("tab counts are disjoint and come from the server summary", async () => {
		const { rpc, api } = fakeClient();
		expect(await api.counts()).toEqual({
			all: 12,
			published: 5,
			scheduled: 3,
			draft: 2,
			unpublished: 2,
		});
		expect(rpc.listMyPosts).not.toHaveBeenCalled();
	});

	it("listPublished asks only for published posts and carries the page token", async () => {
		const { rpc, api } = fakeClient();
		rpc.listMyPosts.mockResolvedValueOnce({
			posts: [],
			nextPageToken: "t2",
		} as never);
		const out = await api.listPublished(12, "t1");
		expect(rpc.listMyPosts).toHaveBeenCalledWith({
			pageSize: 12,
			pageToken: "t1",
			status: PostStatus.PUBLISHED,
		});
		expect(out).toEqual({ items: [], nextPageToken: "t2" });
	});
});
