import { Code, ConnectError } from "@connectrpc/connect";
import { RejectReason, UploadError } from "@hawkr/api/connect/upload";
import { mediaRejectReason } from "@hawkr/ui-text/keys";
import { beforeEach, describe, expect, it, vi } from "vitest";
import en from "@/messages/en.json";
import zhTW from "@/messages/zh-TW.json";

const mocks = vi.hoisted(() => ({
	uploadPublicFile: vi.fn(),
	uploadSecureFile: vi.fn(),
}));
vi.mock("@hawkr/api/connect/upload", async (importOriginal) => ({
	...(await importOriginal<typeof import("@hawkr/api/connect/upload")>()),
	uploadPublicFile: mocks.uploadPublicFile,
	uploadSecureFile: mocks.uploadSecureFile,
}));

import { actionErrorText } from "../../connect/error-text";
import { defaultErrorTextFor, uiTextFor } from "../../i18n/ui-text";
import { GifCropError } from "../../media/gif-crop";
import { uploadSecureDocument } from "../../media/secure-upload";
import { uploadImageFile } from "../../media/upload";
import { AiEnhanceError } from "../../seller/ai-image";

const image = () => new File(["x"], "a.png", { type: "image/png" });

beforeEach(() => {
	mocks.uploadPublicFile.mockReset();
	mocks.uploadSecureFile.mockReset();
});

describe.each([
	["zh-TW", zhTW.errors],
	["en", en.errors],
] as const)("upload failures in %s", (locale, errors) => {
	const texts = defaultErrorTextFor(locale);
	const shown = (run: Promise<unknown>) =>
		run.then(
			() => "resolved",
			(err: unknown) => actionErrorText(err, texts),
		);
	const publicUpload = () =>
		shown(uploadImageFile(image(), undefined, { compress: false }));
	const secureUpload = () => shown(uploadSecureDocument(image(), "id"));

	it.each([
		[new UploadError("aborted", "dev"), errors.upload.cancelled],
		[new UploadError("put_failed", "dev"), errors.upload.networkFailed],
		[
			new UploadError("put_failed", "dev", { status: 403 }),
			errors.upload.failed,
		],
		[new UploadError("poll_timeout", "dev"), errors.upload.pollTimeout],
		[
			new UploadError("unexpected_state", "dev", { state: "EXPIRED" }),
			errors.upload.failed,
		],
		[
			new UploadError("chunk_failed", "dev", { status: 413, chunkIndex: 0 }),
			errors.upload.failed,
		],
		[
			new UploadError("chunk_failed", "dev", { status: 409 }),
			errors.upload.failed,
		],
	])("shows the sentence for %o", async (error, sentence) => {
		mocks.uploadPublicFile.mockRejectedValue(error);
		mocks.uploadSecureFile.mockRejectedValue(error);
		expect(await publicUpload()).toBe(sentence);
		expect(await secureUpload()).toBe(sentence);
	});

	it("hides the browser's message a secure upload wraps", async () => {
		mocks.uploadSecureFile.mockRejectedValue(
			new UploadError("chunk_failed", "Failed to fetch"),
		);
		expect(await secureUpload()).toBe(texts(Code.Unknown));
	});

	it("shows the catalog sentence for a rejected image", async () => {
		mocks.uploadPublicFile.mockResolvedValue({
			state: "rejected",
			stagedToken: "t",
			reason: RejectReason.UNRECOGNIZED_FORMAT,
		});
		const ut = uiTextFor(locale);
		const reason = mediaRejectReason(
			RejectReason.UNRECOGNIZED_FORMAT,
		);
		if (!reason) throw new Error("the catalog has no sentence for the reason");
		expect(ut(reason)).not.toBe(texts(Code.Unknown));
		expect(await publicUpload()).toBe(ut(reason));
	});

	it("shows GIF crop sentences", () => {
		expect(
			actionErrorText(
				new GifCropError("invalid-file", "gif.notAnimated"),
				texts,
			),
		).toBe(errors.gif.notAnimated);
	});

	it("shows the server's sentence behind an image enhancement failure", () => {
		const connect = new ConnectError("developer only", Code.ResourceExhausted);
		expect(
			actionErrorText(new AiEnhanceError(connect, null, false), texts),
		).toBe(texts(Code.ResourceExhausted));
	});
});
