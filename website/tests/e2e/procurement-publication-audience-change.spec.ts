import { expect, test } from "@playwright/test";
import {
	candidateJson,
	candidateSearchJson,
	publicationApprovalJson,
	publicationResultJson,
	RFQ_APPROVAL_ID,
	RFQ_REVISION_ID,
	RFQ_SELLER_PAYLOAD_HASH,
	setupRfqPriceReview,
} from "./helpers/mock-procurement-rfq";

const SECOND_APPROVAL_ID = "1234567890123456903";

test.describe("procurement assistant — 受眾變更使核准失效", {
	tag: ["@ui"],
}, () => {
	test("改選受眾後舊核准不可執行；重新核准後 execute 帶的是新核准", async ({
		page,
	}) => {
		test.setTimeout(60_000);
		const executeBodies: Array<Record<string, unknown>> = [];
		const previewBodies: Array<Record<string, unknown>> = [];
		let approvalCalls = 0;

		await setupRfqPriceReview(page, {
			candidateSearchPollHandler: () =>
				candidateSearchJson("SUCCEEDED", [
					candidateJson("seller-green", "範例鮮果合作社"),
					candidateJson("seller-south", "南方果園"),
					candidateJson("seller-east", "東岸鮮果"),
				]),
			publicationPreviewHandler: (request) => {
				approvalCalls += 1;
				previewBodies.push(request);
				return publicationApprovalJson({
					approvalId:
						approvalCalls === 1 ? RFQ_APPROVAL_ID : SECOND_APPROVAL_ID,
					recipientCount: approvalCalls === 1 ? 1 : 2,
				});
			},
			publicationExecuteHandler: (request) => {
				executeBodies.push(request);
				return publicationResultJson();
			},
		});

		await page
			.getByRole("checkbox", { name: "我已核對這份需求版本與價格範圍" })
			.check();
		await page.getByRole("button", { name: "檢視不可變 RFQ 快照" }).click();
		await expect(
			page.getByRole("heading", { name: "重新確認 RFQ 快照" }),
		).toBeVisible();
		await page
			.getByRole("checkbox", {
				name: "我已重新檢查需求、希望價格與發布受眾；確認後此快照不可變",
			})
			.check();
		await page.getByRole("button", { name: "確認並準備發布" }).click();

		const executeCta = page.getByRole("button", { name: "確認並送出邀請" });
		await expect(executeCta).toBeVisible();
		expect(approvalCalls).toBe(1);

		await page.getByRole("button", { name: "返回候選" }).click();
		for (const id of ["seller-green", "seller-south", "seller-east"]) {
			await page.locator(`label[for="procurement-candidate-${id}"]`).click();
		}
		await expect(
			page.getByRole("checkbox", { name: "選取 範例鮮果合作社" }),
		).not.toBeChecked();

		await expect(executeCta).toBeHidden();
		expect(executeBodies).toHaveLength(0);

		await page.getByRole("button", { name: "建立詢價草稿" }).click();
		await expect(executeCta).toBeHidden();
		await expect(
			page.getByRole("button", { name: "確認並準備發布" }),
		).toBeVisible();

		await page
			.getByRole("checkbox", {
				name: "我已重新檢查需求、希望價格與發布受眾；確認後此快照不可變",
			})
			.check();
		await page.getByRole("button", { name: "確認並準備發布" }).click();
		await expect(executeCta).toBeVisible();
		await executeCta.click();

		expect(approvalCalls).toBe(2);
		expect(executeBodies).toHaveLength(1);
		expect(executeBodies[0]).toMatchObject({
			approvalId: SECOND_APPROVAL_ID,
			expectedRevisionId: RFQ_REVISION_ID,
			payloadHash: RFQ_SELLER_PAYLOAD_HASH,
		});
		expect(previewBodies[1]).toMatchObject({
			selectedCandidateIds: ["seller-south", "seller-east"],
		});
	});
});
