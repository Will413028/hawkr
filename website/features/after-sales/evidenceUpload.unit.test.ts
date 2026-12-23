// @vitest-environment jsdom

import { describe, expect, it, vi } from "vitest";

const secure = vi.hoisted(() =>
	vi.fn(async () => ({ stagedToken: "staged-1", referenceId: "staged-1" })),
);
vi.mock("@/lib/media/secure-upload", () => ({ uploadSecureDocument: secure }));

import { uploadAfterSaleEvidence } from "./evidenceUpload";

describe("after-sale evidence upload", () => {
	it("stages the photo as a private asset and previews the local file", async () => {
		URL.createObjectURL = vi.fn(() => "blob:local");
		const file = new File(["x"], "a.png", { type: "image/png" });

		await expect(uploadAfterSaleEvidence(file, () => {})).resolves.toEqual({
			token: "staged-1",
			previewUrl: "blob:local",
		});
		expect(secure).toHaveBeenCalledWith(
			file,
			"after_sale_evidence",
			expect.any(Function),
		);
	});
});
