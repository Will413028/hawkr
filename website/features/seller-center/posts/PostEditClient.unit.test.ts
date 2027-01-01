// @vitest-environment jsdom

import { Code, ConnectError } from "@connectrpc/connect";
import { PostStatus } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { MyPostDetail } from "@/lib/api/openapi-types";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";

const fetchSellerPostDetail = vi.fn();
const composeProps = vi.fn((_props: unknown) => null);

const scope = {
	workspaceBase: "/seller-center",
	repos: {
		posts: {
			fetchSellerPostDetail: (id: string) => fetchSellerPostDetail(id),
		},
	},
};

vi.mock("@/lib/seller-data/scope", () => ({
	useSellerDataScope: () => scope,
	usePostRepo: () => scope.repos.posts,
}));
vi.mock("./PostComposeClient", () => ({
	default: (props: unknown) => {
		composeProps(props);
		return React.createElement("div", { "data-testid": "compose" });
	},
}));
vi.mock("@/components/shared/BackLink", () => ({
	BackLink: ({ children }: { children: React.ReactNode }) =>
		React.createElement("a", null, children),
}));
vi.mock("@/components/shared/AppIcon", () => ({ default: () => null }));
vi.mock("@/components/shared/SellerPageShell", () => ({
	SellerPageShell: ({ children }: { children: React.ReactNode }) =>
		React.createElement("div", null, children),
}));

import PostEditClient from "./PostEditClient";

function mount(id: string) {
	return render(
		React.createElement(
			IntlTestWrapper,
			null,
			React.createElement(PostEditClient, { id }),
		),
	);
}

function detail(overrides: Partial<MyPostDetail> = {}): MyPostDetail {
	return {
		id: "77",
		sellerId: "7",
		sellerName: "店",
		logoKey: "",
		content: "被平台下架的內容",
		imageKeys: ["img-key"],
		tags: [],
		products: [],
		commentCount: 0,
		likeCount: 0,
		shareCount: 0,
		viewCount: 0,
		isLiked: false,
		createdAt: 1,
		publishStatus: PostStatus.PUBLISHED,
		hiddenAt: 1760000000,
		hiddenReason: "違規",
		...overrides,
	};
}

afterEach(() => {
	cleanup();
	fetchSellerPostDetail.mockReset();
	composeProps.mockClear();
});

describe("PostEditClient", () => {
	it("hydrates the editor from the owner read, also for a platform-hidden post", async () => {
		fetchSellerPostDetail.mockResolvedValue(detail());
		mount("77");

		expect(await screen.findByTestId("compose")).toBeTruthy();
		expect(fetchSellerPostDetail).toHaveBeenCalledWith("77");
		expect(composeProps).toHaveBeenCalledWith({
			edit: {
				id: "77",
				content: "被平台下架的內容",
				imageKey: "img-key",
				publishStatus: PostStatus.PUBLISHED,
				scheduledPublishAt: undefined,
				productId: undefined,
			},
		});
	});

	it("is refresh-safe: a fresh mount reads the post by the URL id alone", async () => {
		fetchSellerPostDetail.mockResolvedValue(
			detail({ publishStatus: PostStatus.DRAFT }),
		);
		const first = mount("77");
		await screen.findByTestId("compose");
		first.unmount();

		mount("77");
		await screen.findByTestId("compose");
		expect(fetchSellerPostDetail).toHaveBeenCalledTimes(2);
	});

	it("shows not-found for a post that is not the store's", async () => {
		fetchSellerPostDetail.mockRejectedValue(
			new ConnectError("not found", Code.NotFound),
		);
		mount("99");

		await waitFor(() =>
			expect(screen.getAllByText("找不到這則動態").length).toBeGreaterThan(0),
		);
		expect(screen.queryByTestId("compose")).toBeNull();
	});

	it("hands the schedule to the editor so saving keeps the image rule", async () => {
		fetchSellerPostDetail.mockResolvedValue(
			detail({
				publishStatus: PostStatus.DRAFT,
				scheduledPublishAt: "2026-12-30T12:00:00.000Z",
			}),
		);
		mount("77");
		await screen.findByTestId("compose");
		expect(composeProps).toHaveBeenCalledWith({
			edit: expect.objectContaining({
				publishStatus: PostStatus.DRAFT,
				scheduledPublishAt: "2026-12-30T12:00:00.000Z",
			}),
		});
	});

	it("shows a load failure for anything else", async () => {
		fetchSellerPostDetail.mockRejectedValue(
			new ConnectError("HTTP 503", Code.Unavailable),
		);
		mount("77");

		expect(await screen.findByText("載入動態失敗")).toBeTruthy();
	});
});
