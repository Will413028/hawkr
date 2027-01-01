// @vitest-environment jsdom

import { Code, ConnectError } from "@connectrpc/connect";
import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { PostStatus } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import {
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";

const createSellerPost = vi.fn();
const updateSellerPost = vi.fn();
const scheduleSellerPost = vi.fn();
const uploadImageFile = vi.fn();
const refresh = vi.fn();
const push = vi.fn();
const state = vi.hoisted(() => ({ denied: [] as number[] }));
const productList = { products: [], loading: false };

const scope = {
	workspaceBase: "/seller-center",
	ownerStoreName: null,
	hasCapability: (capability: Capability) => !state.denied.includes(capability),
	repos: {
		posts: {
			createSellerPost: (...args: unknown[]) => createSellerPost(...args),
			updateSellerPost: (...args: unknown[]) => updateSellerPost(...args),
			scheduleSellerPost: (...args: unknown[]) => scheduleSellerPost(...args),
		},
		media: {
			uploadImageFile: (file: File) => uploadImageFile(file),
		},
	},
};

vi.mock("@/lib/seller-data/scope", () => ({
	useSellerDataScope: () => scope,
	usePostRepo: () => scope.repos.posts,
	useMediaUploadRepo: () => scope.repos.media,
}));
vi.mock("@/lib/hooks/useSellerSelf", () => ({
	useSellerSelf: () => ({
		data: { store: { storeName: "山腳果園" } },
		loading: false,
	}),
}));
vi.mock("@/lib/hooks/useSellerProducts", () => ({
	useMyProducts: () => productList,
}));
vi.mock("@/lib/hooks/useSellerPosts", () => ({
	useRefreshSellerPosts: () => refresh,
}));
vi.mock("@/lib/navigation/use-observed-router", () => ({
	useObservedRouter: () => ({ push, refresh: vi.fn() }),
}));
vi.mock("@/components/shared/BackLink", () => ({ BackLink: () => null }));
vi.mock("@/components/shared/AppIcon", () => ({ default: () => null }));
vi.mock("@/components/shared/AiSparkleIcon", () => ({ default: () => null }));
vi.mock("@/components/shared/AppImage", () => ({ default: () => null }));
vi.mock("@/features/seller/components/AiImageEnhanceDialog", () => ({
	default: () => null,
}));
vi.mock("@/components/ui/ImageCropDialog", () => ({
	ImageCropDialog: ({
		files,
		onCropped,
	}: {
		files: File[];
		onCropped: (file: File) => void;
	}) =>
		files.length
			? React.createElement(
					"button",
					{ type: "button", onClick: () => onCropped(files[0] as File) },
					"use-crop",
				)
			: null,
}));

import PostComposeClient, {
	type PostComposeEditTarget,
} from "./PostComposeClient";

function mount(edit?: PostComposeEditTarget) {
	return render(
		React.createElement(
			IntlTestWrapper,
			null,
			React.createElement(
				PostComposeClient as React.FC<{ edit?: PostComposeEditTarget }>,
				{ edit },
			),
		),
	);
}

function typeBody(text: string) {
	fireEvent.change(screen.getByRole("textbox"), { target: { value: text } });
}

function pickImage(container: HTMLElement) {
	const input = container.querySelector(
		'input[type="file"]',
	) as HTMLInputElement;
	fireEvent.change(input, {
		target: { files: [new File(["x"], "a.png", { type: "image/png" })] },
	});
	fireEvent.click(screen.getByText("use-crop"));
}

function submitButton(): HTMLButtonElement {
	return document.querySelector(
		'button[form="post-compose-form"]',
	) as HTMLButtonElement;
}

function submit(container: HTMLElement) {
	fireEvent.submit(container.querySelector("form") as HTMLFormElement);
}

function choose(label: string) {
	fireEvent.click(screen.getByRole("radio", { name: label }));
}

class SilentResizeObserver {
	observe() {}
	unobserve() {}
	disconnect() {}
}

globalThis.ResizeObserver = SilentResizeObserver;
URL.createObjectURL = () => "blob:preview";
URL.revokeObjectURL = () => {};

afterEach(() => {
	cleanup();
	vi.resetAllMocks();
	state.denied = [];
});

describe("post composer", () => {
	it("defaults to publishing now and needs an image for it", async () => {
		const { container } = mount();
		expect(
			(screen.getByRole("radio", { name: "立即發布" }) as HTMLInputElement)
				.checked,
		).toBe(true);
		expect(submitButton().textContent).toContain("發布");
		expect(submitButton().getAttribute("data-image-required")).toBe("true");
		typeBody("今天採收");
		submit(container);
		await Promise.resolve();
		expect(createSellerPost).not.toHaveBeenCalled();
	});

	it("publishes with one create call", async () => {
		uploadImageFile.mockResolvedValue({ stagedToken: "stg" });
		createSellerPost.mockResolvedValue({ id: "p" });
		const { container } = mount();
		typeBody("今天採收 #椪柑");
		pickImage(container);
		submit(container);
		await waitFor(() => expect(push).toHaveBeenCalled());
		expect(createSellerPost).toHaveBeenCalledExactlyOnceWith(
			expect.objectContaining({
				content: "今天採收 #椪柑",
				stagedToken: "stg",
				tags: ["椪柑"],
				release: { kind: "publish" },
			}),
			expect.any(String),
		);
		expect(scheduleSellerPost).not.toHaveBeenCalled();
	});

	it("saves a draft without an image", async () => {
		createSellerPost.mockResolvedValue({ id: "p" });
		const { container } = mount();
		choose("存成草稿");
		expect(submitButton().textContent).toContain("存成草稿");
		expect(submitButton().getAttribute("data-image-required")).toBeNull();
		typeBody("還在寫");
		submit(container);
		await waitFor(() => expect(createSellerPost).toHaveBeenCalled());
		expect(createSellerPost.mock.calls[0]?.[0]).toMatchObject({
			release: { kind: "draft" },
		});
		expect(uploadImageFile).not.toHaveBeenCalled();
	});

	it("schedules in the same create call, reading the time as Taipei time", async () => {
		uploadImageFile.mockResolvedValue({ stagedToken: "stg" });
		createSellerPost.mockResolvedValue({ id: "p" });
		const { container } = mount();
		typeBody("預告");
		pickImage(container);
		choose("排程發布");
		const day = new Date(Date.now() + 3 * 86_400_000)
			.toISOString()
			.slice(0, 10);
		fireEvent.change(screen.getByLabelText("發布時間"), {
			target: { value: `${day}T20:00` },
		});
		submit(container);
		await waitFor(() => expect(createSellerPost).toHaveBeenCalled());
		expect(createSellerPost.mock.calls[0]?.[0]).toMatchObject({
			release: {
				kind: "schedule",
				publishTime: new Date(`${day}T12:00:00.000Z`),
			},
		});
		expect(scheduleSellerPost).not.toHaveBeenCalled();
	});

	it("refuses a schedule without a time", async () => {
		const { container } = mount();
		typeBody("預告");
		pickImage(container);
		choose("排程發布");
		submit(container);
		expect(await screen.findByRole("alert")).toBeTruthy();
		expect(createSellerPost).not.toHaveBeenCalled();
	});

	it("offers only the draft, with the reason, without the publish capability", () => {
		state.denied = [Capability.POSTS_PUBLISH];
		mount();
		expect(screen.getAllByRole("radio")).toHaveLength(1);
		expect(submitButton().textContent).toContain("存成草稿");
		expect(screen.getByText(/只能存成草稿/)).toBeTruthy();
	});

	it("sends one create for a double submit", async () => {
		createSellerPost.mockReturnValue(new Promise(() => {}));
		const { container } = mount();
		choose("存成草稿");
		typeBody("一次");
		submit(container);
		submit(container);
		await Promise.resolve();
		expect(createSellerPost).toHaveBeenCalledTimes(1);
	});

	it("keeps the request id and the upload for a retry of the same content", async () => {
		uploadImageFile.mockResolvedValue({ stagedToken: "stg" });
		createSellerPost.mockRejectedValue(new TypeError("Failed to fetch"));
		const { container } = mount();
		typeBody("重試");
		pickImage(container);
		submit(container);
		await screen.findByRole("alert");
		submit(container);
		await waitFor(() => expect(createSellerPost).toHaveBeenCalledTimes(2));
		expect(createSellerPost.mock.calls[1]?.[1]).toBe(
			createSellerPost.mock.calls[0]?.[1],
		);
		expect(uploadImageFile).toHaveBeenCalledTimes(1);

		await waitFor(() => expect(submitButton().disabled).toBe(false));
		typeBody("改過內容");
		submit(container);
		await waitFor(() => expect(createSellerPost).toHaveBeenCalledTimes(3));
		expect(createSellerPost.mock.calls[2]?.[1]).not.toBe(
			createSellerPost.mock.calls[0]?.[1],
		);
	});

	it("uploads the image again after the server refused the post", async () => {
		uploadImageFile
			.mockResolvedValueOnce({ stagedToken: "expired" })
			.mockResolvedValueOnce({ stagedToken: "fresh" });
		createSellerPost
			.mockRejectedValueOnce(
				new ConnectError("這筆上傳已過期", Code.FailedPrecondition),
			)
			.mockResolvedValueOnce({ id: "p" });
		const { container } = mount();
		typeBody("重傳");
		pickImage(container);
		submit(container);
		await screen.findByRole("alert");
		submit(container);
		await waitFor(() => expect(createSellerPost).toHaveBeenCalledTimes(2));
		expect(createSellerPost.mock.calls[1]?.[0]).toMatchObject({
			stagedToken: "fresh",
		});
	});

	it("keeps the upload and the request id when the outcome is unknown", async () => {
		uploadImageFile.mockResolvedValue({ stagedToken: "stg" });
		createSellerPost.mockRejectedValue(
			new ConnectError("逾時", Code.DeadlineExceeded),
		);
		const { container } = mount();
		typeBody("逾時");
		pickImage(container);
		submit(container);
		await screen.findByRole("alert");
		submit(container);
		await waitFor(() => expect(createSellerPost).toHaveBeenCalledTimes(2));
		expect(uploadImageFile).toHaveBeenCalledTimes(1);
		expect(createSellerPost.mock.calls[1]?.[1]).toBe(
			createSellerPost.mock.calls[0]?.[1],
		);
	});

	it("edits a draft without touching its state, and needs no image", async () => {
		updateSellerPost.mockResolvedValue(undefined);
		const { container } = mount({
			id: "7",
			content: "舊內容",
			etag: "e1",
			publishStatus: PostStatus.DRAFT,
		});
		expect(screen.queryByRole("radio")).toBeNull();
		submit(container);
		await waitFor(() => expect(updateSellerPost).toHaveBeenCalled());
		expect(updateSellerPost.mock.calls[0]?.[2]).toBe("e1");
		expect(createSellerPost).not.toHaveBeenCalled();
		expect(scheduleSellerPost).not.toHaveBeenCalled();
	});

	it("needs an image to save a scheduled post", async () => {
		const { container } = mount({
			id: "7",
			content: "排程中",
			etag: "e1",
			publishStatus: PostStatus.DRAFT,
			scheduledPublishAt: "2026-12-30T12:00:00.000Z",
		});
		submit(container);
		await Promise.resolve();
		expect(updateSellerPost).not.toHaveBeenCalled();
	});
});
