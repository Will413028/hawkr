import { Code } from "@connectrpc/connect";
import { UploadError } from "@hawkr/api/connect/upload";
import { beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
	uploadPublicFile: vi.fn(),
	uploadSecureFile: vi.fn(),
}));
vi.mock("@hawkr/api/connect/upload", async (importOriginal) => ({
	...(await importOriginal<typeof import("@hawkr/api/connect/upload")>()),
	uploadPublicFile: mocks.uploadPublicFile,
	uploadSecureFile: mocks.uploadSecureFile,
}));
vi.mock("@/lib/intl/active-locale", () => ({ activeLocale: () => "zh-TW" }));

import { actionErrorText } from "../../connect/error-text";
import { GifCropError } from "../../media/gif-crop";
import { uploadSecureDocument } from "../../media/secure-upload";
import { uploadImageFile } from "../../media/upload";
import { AiEnhanceError } from "../../seller/ai-image";

const defaults = (code: Code) => `default-${Code[code]}`;
const shown = (run: Promise<unknown>) =>
	run.then(
		() => "resolved",
		(err: unknown) => actionErrorText(err, defaults),
	);

const image = () => new File(["x"], "a.png", { type: "image/png" });

beforeEach(() => {
	mocks.uploadPublicFile.mockReset();
	mocks.uploadSecureFile.mockReset();
});

describe("sentences the website throws stay on screen", () => {
	it("keeps the shared uploader's sentence for a public upload", async () => {
		mocks.uploadPublicFile.mockRejectedValue(
			new UploadError("put_failed", "上傳失敗（網路錯誤）"),
		);
		expect(
			await shown(uploadImageFile(image(), undefined, { compress: false })),
		).toBe("上傳失敗（網路錯誤）");
	});

	it("keeps the shared uploader's sentence for a secure upload", async () => {
		mocks.uploadSecureFile.mockRejectedValue(
			new UploadError("chunk_failed", "段 0 上傳回 HTTP 413", 413),
		);
		expect(await shown(uploadSecureDocument(image(), "id"))).toBe(
			"段 0 上傳回 HTTP 413",
		);
	});

	it("hides the browser's message a secure upload wraps", async () => {
		mocks.uploadSecureFile.mockRejectedValue(
			new UploadError("chunk_failed", "Failed to fetch"),
		);
		expect(await shown(uploadSecureDocument(image(), "id"))).toBe(
			"default-Unknown",
		);
	});

	it("keeps GIF crop and image enhancement sentences", () => {
		expect(
			actionErrorText(
				new GifCropError("invalid-file", "選取的檔案不是 GIF 動畫。"),
				defaults,
			),
		).toBe("選取的檔案不是 GIF 動畫。");
		expect(
			actionErrorText(new AiEnhanceError("額度已用完", null, false), defaults),
		).toBe("額度已用完");
	});
});
