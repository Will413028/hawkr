import { RejectReason } from "@hawkr/api/connect/upload";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
	uploadPublicFile: vi.fn(),
}));

vi.mock("@hawkr/api/connect/upload", async (importOriginal) => ({
	...(await importOriginal<typeof import("@hawkr/api/connect/upload")>()),
	uploadPublicFile: mocks.uploadPublicFile,
}));

vi.mock("@/lib/intl/active-locale", () => ({
	activeLocale: () => "zh-TW",
}));

import { createMediaUploadRepo, uploadImageFile } from "../upload";

beforeEach(() => {
	mocks.uploadPublicFile.mockReset();
	vi.stubGlobal("URL", {
		...URL,
		createObjectURL: () => "blob:local-preview",
	});
});

afterEach(() => {
	vi.unstubAllGlobals();
});

describe("uploadImageFile", () => {
	it("uploads the bytes through MediaAppService and previews from a local object URL", async () => {
		const file = new File([new Uint8Array([1, 2, 3])], "avatar.png", {
			type: "image/png",
		});
		mocks.uploadPublicFile.mockResolvedValue({
			state: "ready",
			stagedToken: "staged-token",
		});

		const result = await uploadImageFile(file, undefined, { compress: false });

		expect(result).toEqual({
			previewUrl: "blob:local-preview",
			stagedToken: "staged-token",
		});
		expect(mocks.uploadPublicFile).toHaveBeenCalledTimes(1);
		expect(mocks.uploadPublicFile.mock.calls[0]?.[1]).toBe(file);
	});

	it("sends a processed GIF as is, without flattening or WebP recompression", async () => {
		const bytes = new Uint8Array(2 * 1024 * 1024 + 1);
		bytes.set([0x47, 0x49, 0x46, 0x38, 0x39, 0x61]);
		const file = new File([bytes], "animation-crop.gif", { type: "image/gif" });
		mocks.uploadPublicFile.mockResolvedValue({
			state: "ready",
			stagedToken: "gif-token",
		});

		await uploadImageFile(file);

		expect(mocks.uploadPublicFile.mock.calls[0]?.[1]).toBe(file);
	});

	it("reports the RejectReason when the upload is rejected", async () => {
		const file = new File([new Uint8Array([1])], "a.png", {
			type: "image/png",
		});
		mocks.uploadPublicFile.mockResolvedValue({
			state: "rejected",
			stagedToken: "t",
			reason: RejectReason.UNRECOGNIZED_FORMAT,
		});

		await expect(
			uploadImageFile(file, undefined, { compress: false }),
		).rejects.toMatchObject({
			name: "MediaRejectedError",
			reason: RejectReason.UNRECOGNIZED_FORMAT,
		});
	});

	it("rejects non-image files before any request", async () => {
		const file = new File(["x"], "a.txt", { type: "text/plain" });
		await expect(uploadImageFile(file)).rejects.toMatchObject({
			code: "upload.imageOnly",
		});
		expect(mocks.uploadPublicFile).not.toHaveBeenCalled();
	});
});

describe("delegated media upload repo", () => {
	it("uploads through the injected media client, as the delegated workspace does", async () => {
		mocks.uploadPublicFile.mockResolvedValue({
			state: "ready",
			stagedToken: "tok.1",
		});
		const client = {} as never;
		const file = new File([new Uint8Array([1, 2, 3])], "a.png", {
			type: "image/png",
		});

		const result = await createMediaUploadRepo(() => client).uploadImageFile(
			file,
			undefined,
			{ compress: false },
		);

		expect(result.stagedToken).toBe("tok.1");
		expect(mocks.uploadPublicFile.mock.calls[0]?.[0]).toBe(client);
	});
});
