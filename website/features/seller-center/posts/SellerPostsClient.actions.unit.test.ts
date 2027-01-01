// @vitest-environment jsdom

import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { PostStatus } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { PostListItem } from "@/lib/api/openapi-types";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";

const state = vi.hoisted(() => ({ denied: [] as number[] }));
const fetchSellerPosts = vi.fn();
const cancelSellerPostSchedule = vi.fn();
const deleteSellerPost = vi.fn();
const scheduleSellerPost = vi.fn();
const fetchPostCounts = vi.fn();

const scope = {
	workspaceBase: "/adm/s",
	ownerStoreId: "7",
	hasCapability: (capability: Capability) => !state.denied.includes(capability),
	keys: {
		posts: (id: string, params: unknown) => ["posts", id, params],
	},
	canRead: () => true,
	repos: {
		posts: {
			deleteSellerPost: (...args: unknown[]) => deleteSellerPost(...args),
			fetchSellerPosts: (...args: unknown[]) => fetchSellerPosts(...args),
			fetchPostCounts: () => fetchPostCounts(),
			fetchSellerPostDetail: vi.fn(),
			cancelSellerPostSchedule: (...args: unknown[]) =>
				cancelSellerPostSchedule(...args),
			scheduleSellerPost: (...args: unknown[]) => scheduleSellerPost(...args),
		},
	},
};

vi.mock("@/lib/seller-data/scope", () => ({
	useSellerDataScope: () => scope,
	usePostRepo: () => scope.repos.posts,
}));
vi.mock("@/lib/hooks/useSellerSelf", () => ({
	useSellerSelf: () => ({ data: null, loading: false }),
}));
vi.mock("@/lib/hooks/useSellerPosts", () => ({
	useRefreshSellerPosts: () => async () => {},
}));
vi.mock("@/components/shared/useSellerIdentity", () => ({
	useSellerIdentity: () => ({ isSuspended: false }),
}));
vi.mock("@/components/shared/Link", () => ({
	default: ({ href, children }: { href: string; children: React.ReactNode }) =>
		React.createElement("a", { href }, children),
}));
vi.mock("./SellerPostDetailModal", () => ({ default: () => null }));
vi.mock("@/components/shared/SellerPageShell", () => ({
	SellerPageShell: ({ children }: { children: React.ReactNode }) =>
		React.createElement("div", null, children),
}));
vi.mock("@/components/shared/AppImage", () => ({ default: () => null }));
vi.mock("@/components/shared/AppIcon", () => ({ default: () => null }));
vi.mock("@/features/feed/components/PostMetricIcons", () => ({
	PostImageIcon: () => null,
}));
vi.mock("@/features/seller-center", () => ({
	SellerEmptyState: () => null,
	SellerPostsSkeleton: () => null,
}));
vi.mock(
	"@/features/seller-center/components/SellerMobileDisclosureList",
	() => ({
		SellerMobileDisclosureIcon: () => null,
		SellerMobileDisclosureList: () => null,
	}),
);
vi.mock("@/features/seller-center/components/SellerPageSkeletons", () => ({
	SellerMobileDisclosureSkeleton: () => null,
}));
vi.mock("./useSellerPostsViewport", () => ({
	useSellerPostsViewport: () => "desktop",
}));

import SellerPostsClient from "./SellerPostsClient";

const SCHEDULED: PostListItem = {
	id: "1",
	sellerId: "7",
	storeCode: "",
	sellerName: "店",
	logoKey: "",
	content: "排程貼文",
	imageKeys: ["k"],
	tags: [],
	product: null,
	commentCount: 0,
	likeCount: 0,
	shareCount: 0,
	viewCount: 0,
	isLiked: false,
	createdAt: 1,
	etag: "e1",
	publishStatus: PostStatus.UNPUBLISHED,
	scheduledPublishAt: new Date(Date.now() + 3 * 86_400_000).toISOString(),
};

function mount(
	fetchPage: (...args: unknown[]) => Promise<unknown> = async () => ({
		items: [SCHEDULED],
		nextPageToken: "",
	}),
) {
	fetchSellerPosts.mockImplementation(fetchPage);
	fetchPostCounts.mockResolvedValue({
		all: 61,
		published: 55,
		scheduled: 3,
		draft: 2,
		unpublished: 1,
	});
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	return render(
		React.createElement(
			IntlTestWrapper,
			null,
			React.createElement(
				QueryClientProvider,
				{ client },
				React.createElement(SellerPostsClient),
			),
		),
	);
}

const button = (name: string | RegExp) =>
	screen.queryByRole("button", { name });

afterEach(() => {
	cleanup();
	vi.resetAllMocks();
	state.denied = [];
});

describe("seller posts list actions", () => {
	it("shows the server counts and asks the server for the chosen tab", async () => {
		mount();
		await waitFor(() => expect(button("已排程 3")).toBeTruthy());
		expect(button("全部 61")).toBeTruthy();
		fireEvent.click(screen.getByRole("button", { name: "已排程 3" }));
		await waitFor(() =>
			expect(fetchSellerPosts).toHaveBeenLastCalledWith("7", {
				pageSize: 50,
				filter: "scheduled",
				pageToken: "",
			}),
		);
	});

	it("offers reschedule and cancel, not publish, on a scheduled post", async () => {
		mount();
		await waitFor(() => expect(button("改期")).toBeTruthy());
		expect(button("取消排程")).toBeTruthy();
		expect(button("重新上架")).toBeNull();
		fireEvent.click(screen.getByRole("button", { name: "取消排程" }));
		await waitFor(() =>
			expect(cancelSellerPostSchedule).toHaveBeenCalledWith("1", "e1"),
		);
	});

	it("reschedules with only a new time", async () => {
		mount();
		await waitFor(() => expect(button("改期")).toBeTruthy());
		fireEvent.click(screen.getByRole("button", { name: "改期" }));
		fireEvent.click(screen.getByRole("button", { name: "儲存新時間" }));
		await waitFor(() =>
			expect(scheduleSellerPost).toHaveBeenCalledWith(
				"1",
				expect.any(Date),
				"e1",
			),
		);
	});

	it.each([
		["posts.delete", Capability.POSTS_DELETE, ["刪除"], ["改期", "取消排程"]],
		["posts.publish", Capability.POSTS_PUBLISH, ["改期", "取消排程"], ["刪除"]],
	])(
		"hides the buttons %s guards and keeps the rest",
		async (_name, denied, hidden, kept) => {
			state.denied = [denied as Capability];
			mount();
			await waitFor(() => expect(button(kept[0] as string)).toBeTruthy());
			for (const name of hidden) expect(button(name)).toBeNull();
			for (const name of kept) expect(button(name)).toBeTruthy();
		},
	);

	it("deletes the version the row shows", async () => {
		vi.spyOn(window, "confirm").mockReturnValue(true);
		mount();
		await waitFor(() => expect(button("刪除")).toBeTruthy());
		fireEvent.click(screen.getByRole("button", { name: "刪除" }));
		await waitFor(() =>
			expect(deleteSellerPost).toHaveBeenCalledWith("1", "e1"),
		);
	});

	it("loads the next page and keeps the first", async () => {
		mount(async (...args: unknown[]) =>
			(args[1] as { pageToken: string }).pageToken === "p2"
				? {
						items: [{ ...SCHEDULED, id: "2", content: "第二頁貼文" }],
						nextPageToken: "",
					}
				: { items: [SCHEDULED], nextPageToken: "p2" },
		);
		await waitFor(() => expect(button("載入更多")).toBeTruthy());
		fireEvent.click(screen.getByRole("button", { name: "載入更多" }));
		await waitFor(() =>
			expect(screen.getAllByText("第二頁貼文").length).toBeGreaterThan(0),
		);
		expect(screen.getAllByText("排程貼文").length).toBeGreaterThan(0);
		expect(button("載入更多")).toBeNull();
	});

	it("hides new post and edit without posts.write", async () => {
		state.denied = [Capability.POSTS_WRITE];
		mount();
		await waitFor(() => expect(button("改期")).toBeTruthy());
		expect(screen.queryByText("編輯")).toBeNull();
		expect(screen.queryByText("發布動態")).toBeNull();
	});
});
