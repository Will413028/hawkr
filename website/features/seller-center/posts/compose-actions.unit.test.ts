import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const ROOT = fileURLToPath(new URL("../../..", import.meta.url));
const COMPOSE = "features/seller-center/posts/PostComposeClient.tsx";

function stripComments(source: string): string {
	const kept: string[] = [];
	let inBlock = false;
	for (const line of source.split("\n")) {
		const trimmed = line.trim();
		if (inBlock) {
			if (trimmed.includes("*/")) inBlock = false;
			continue;
		}
		if (trimmed.startsWith("//") || trimmed.startsWith("*")) continue;
		if (trimmed.startsWith("/*") || trimmed.startsWith("{/*")) {
			if (!trimmed.includes("*/")) inBlock = true;
			continue;
		}
		kept.push(line);
	}
	return kept.join("\n");
}

const raw = readFileSync(`${ROOT}/${COMPOSE}`, "utf8");
const rendered = stripComments(raw);

function buttonBefore(label: string): string {
	const labelAt = rendered.lastIndexOf(label);
	expect(labelAt).toBeGreaterThan(-1);
	const buttonAt = rendered.lastIndexOf("<Button", labelAt);
	expect(buttonAt).toBeGreaterThan(-1);
	return rendered.slice(buttonAt, labelAt);
}

describe("代行建立貼文：兩條路徑都要顯性", () => {
	it("剝註解後仍留著 JSX 文字（否則底下每一條都會空過）", () => {
		expect(rendered).toContain("adm-post-compose__bar-actions");
		expect(rendered).not.toContain("代行原因");
	});

	it("兩顆按鈕的文字都在 JSX 裡", () => {
		expect(rendered).toContain("儲存，暫不發布");
		expect(rendered).toContain("儲存並發布");
	});

	it("有 posts.publish 時「儲存並發布」是主要按鈕", () => {
		const publish = rendered.lastIndexOf("儲存並發布");
		expect(publish).toBeGreaterThan(-1);
		const button = rendered.slice(
			rendered.lastIndexOf("<Button", publish),
			publish,
		);
		expect(button).not.toContain("variant=");
	});

	it("缺 posts.publish 時「暫不發布」升為主要，不留一顆孤零零的次要按鈕", () => {
		expect(rendered).toMatch(
			/variant=\{canPublishPosts && !isEdit \? "bordered" : "solid"\}/,
		);
	});

	it("缺 posts.publish 時補一句說明，而不是靜默少一顆按鈕", () => {
		expect(rendered).toMatch(/\{canPublishPosts \|\| isEdit \? null : \(/);
		expect(rendered).toContain("本次工作階段沒有「貼文發布」授權");
	});

	it("不得改回 disabled（推翻 L3857 的裁決）", () => {
		expect(raw).not.toContain("disabled={!canPublishPosts}");
		expect(raw).not.toContain("disabled={delegated && !canPublishPosts}");
	});

	it("兩顆按鈕各自帶 loading，不共用一個布林", () => {
		expect(rendered).toContain('isLoading={submittingIntent === "draft"}');
		expect(rendered).toContain('isLoading={submittingIntent === "publish"}');
	});

	it("只有已確認的 imagePreview 能解除發布照片閘門", () => {
		expect(rendered).toMatch(
			/const\s+\w*[Hh]as(?:Publish)?Image\w*\s*=\s*Boolean\(imagePreview\)/,
		);
		expect(rendered).not.toMatch(
			/const\s+\w*[Hh]as(?:Publish)?Image\w*\s*=\s*Boolean\(pendingImage\)/,
		);
	});

	it("送出層同時守賣家自助發布與顯式 publish intent，且在任何 mutation 前擋下無圖", () => {
		const submitStart = rendered.indexOf(
			'const submitPost = async (intent: "draft" | "publish") =>',
		);
		const firstMutation = rendered.indexOf(
			"setSubmittingIntent(intent)",
			submitStart,
		);
		expect(submitStart).toBeGreaterThan(-1);
		expect(firstMutation).toBeGreaterThan(submitStart);
		const guard = rendered.slice(submitStart, firstMutation);

		expect(guard).toContain("imagePreview");
		expect(guard).toMatch(
			/const publishing = !delegated \|\| intent === "publish";/,
		);
		expect(guard).toMatch(
			/if \(publishing && !imagePreview\) \{\s*promptForRequiredImage\(\);\s*return;/,
		);
	});

	it("賣家自助與代行的發布按鈕都有缺圖狀態，且停用條件使用發布專屬 gate", () => {
		const selfSaveAt = rendered.indexOf('form="post-compose-form"');
		expect(selfSaveAt).toBeGreaterThan(-1);
		const selfButtonStart = rendered.lastIndexOf("<Button", selfSaveAt);
		const selfButtonEnd = rendered.indexOf(">", selfSaveAt);
		const selfButton = rendered.slice(selfButtonStart, selfButtonEnd);
		const delegatedPublishButton = buttonBefore("儲存並發布");

		for (const [surface, button] of [
			["賣家自助", selfButton],
			["代行發布", delegatedPublishButton],
		] as const) {
			expect(button, surface).toContain("data-image-required=");
			expect(button, surface).toContain("aria-disabled=");
		}
		expect(rendered).toContain(
			"const sellerSubmitDisabled = submitting || (hasImage && !hasContent);",
		);
		expect(selfButton).toContain("disabled={sellerSubmitDisabled}");
		expect(delegatedPublishButton).toContain(
			"disabled={submitting || (hasImage && !hasContent)}",
		);
	});

	it("儲存未發布草稿仍只受內容與 submitting 控制，不被照片 gate 汙染", () => {
		expect(rendered).toContain("const hasContent = content.trim().length > 0;");
		expect(rendered).toContain(
			"const canSaveDraft = hasContent && !submitting;",
		);
		const draftButton = buttonBefore("儲存，暫不發布");
		expect(draftButton).toContain("disabled={!canSaveDraft}");
		expect(draftButton).not.toContain("data-image-required");
		expect(draftButton).not.toContain("imagePreview");
	});
});
