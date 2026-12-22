import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import path from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("..", import.meta.url));
const readSource = (relativePath: string) =>
	readFileSync(path.join(root, relativePath), "utf8");

const candidateBrowser = readSource(
	"features/procurement-assistant/CandidateBrowser.tsx",
);
const candidateCanvas = readSource(
	"features/procurement-assistant/CandidateCanvas.tsx",
);
const assistantWorkspace = readSource(
	"features/procurement-assistant/AssistantWorkspace.tsx",
);
const rfqDraft = readSource("features/procurement-assistant/RfqDraftFlow.tsx");
const sessionHook = readSource(
	"features/procurement-assistant/useProcurementSession.ts",
);
const priceContract = readSource(
	"features/procurement-assistant/rfq-price-contract.ts",
);
const publicationContract = readSource(
	"features/procurement-assistant/rfq-publication-contract.ts",
);
const procurementCss = readSource("styles/features/procurement-assistant.css");

test("selected candidates open the typed RFQ price confirmation inside the workspace", () => {
	assert.match(candidateBrowser, /建立詢價草稿/);
	assert.match(candidateBrowser, /onStartRfqDraft\(selectedCandidates\)/);
	assert.match(candidateCanvas, /<RfqDraftFlow/);
	assert.match(candidateCanvas, /onPreviewRfqPrice=\{onPreviewRfqPrice\}/);
	assert.doesNotMatch(candidateCanvas, /onConfirmRfqSnapshot/);
});

test("the live RFQ flow goes through the Connect price preview and publication RPCs, never legacy publication", () => {
	assert.match(sessionHook, /buyerProcurementClient\(\)\.previewRfqPrice\(/);
	assert.match(
		sessionHook,
		/buyerProcurementClient\(\)\.previewRfqPublication\(/,
	);
	assert.match(
		sessionHook,
		/buyerProcurementClient\(\)\.executeRfqPublication\(/,
	);
	assert.doesNotMatch(sessionHook, /rfq-confirmations|confirmRfqSnapshot/);
	assert.doesNotMatch(rfqDraft, /quote-batches|onPublish|onPublished/);
	assert.doesNotMatch(rfqDraft, /apiClient|\.authed\.|fetch\(/);
	assert.match(rfqDraft, /確認並準備發布/);
	assert.match(rfqDraft, /!publicationReconfirmed/);
	assert.match(
		rfqDraft,
		/aria-describedby="assistant-rfq-publication-meaning"/,
	);
	assert.doesNotMatch(rfqDraft, /發布詢價（尚未開放）/);
});

test("the preview always carries the buyer's range; there is no pricing-mode switch and no prefill from the server", () => {
	assert.doesNotMatch(rfqDraft, /pricingMode|RfqPricingMode|PRICEBOOK_GUIDED/);
	assert.doesNotMatch(rfqDraft, /type="radio"/);
	assert.match(
		rfqDraft,
		/buyerRequestedRange: \{[\s\S]*?lowerBoundAmount: desiredPriceLower\.trim\(\)/,
	);
	assert.doesNotMatch(rfqDraft, /setDesiredPriceLower\(\s*result/);
});

test("quantity, unit, city and delivery date are persisted-slot read-only fields", () => {
	for (const label of [
		"需求數量",
		"單位",
		'\\{t\\("deliveryAreaLabel"\\)\\}',
		"交貨日期",
	]) {
		const field = rfqDraft.match(
			new RegExp(`<span>${label}<\\/span>[\\s\\S]*?<input[\\s\\S]*?\\/>`),
		)?.[0];
		assert.ok(field, label);
		assert.match(field, /readOnly/, label);
		assert.doesNotMatch(field, /onChange/, label);
	}
	assert.match(rfqDraft, /t\("rfqReadonlyHelp"\)/);
	const messages = JSON.parse(
		readFileSync(new URL("../messages/zh-TW.json", import.meta.url), "utf8"),
	).procurementAssistant;
	assert.match(messages.rfqReadonlyHelp, /完整地址成交後才會提供給賣家/);
	assert.match(messages.rfqReadonlyHelp, /回到對話產生新的需求版本/);
});

test("只接受完全相符預設不勾，勾選狀態原樣帶進發布預覽並作廢舊核准", () => {
	assert.match(
		rfqDraft,
		/\[exactMatchRequired, setExactMatchRequired\] = React\.useState\(false\)/,
	);
	assert.match(
		rfqDraft,
		/setExactMatchRequired\(event\.currentTarget\.checked\);\s*invalidatePublicationApproval\(\);/,
	);
	assert.match(
		rfqDraft,
		/buyerNote: buyerNote\.trim\(\),\s*exactMatchRequired,/,
	);
	assert.match(sessionHook, /exactMatchRequired: command\.exactMatchRequired,/);
});

test("publication preview and execute retries reuse their stored client request id", () => {
	assert.match(
		rfqDraft,
		/stored\?\.fingerprint === fingerprint[\s\S]*?stored\.clientRequestId/,
	);
	assert.match(
		rfqDraft,
		/publicationPreviewIdRef\.current = \{ fingerprint, clientRequestId \}/,
	);
	assert.match(
		rfqDraft,
		/executeCommandRef\.current = \{ approvalFingerprint, clientRequestId \}/,
	);
	assert.match(rfqDraft, /以原操作重試/);
	const previewRfqPriceBody = sessionHook.match(
		/\tconst previewRfqPrice = React\.useCallback\([\s\S]*?\n\t\);/,
	)?.[0];
	assert.ok(
		previewRfqPriceBody,
		"previewRfqPrice not found in useProcurementSession.ts",
	);
	assert.doesNotMatch(previewRfqPriceBody, /randomUUID/);
});

test("the price acknowledgement is fail-closed and navigation locks while the publication mutation is in flight", () => {
	assert.match(rfqDraft, /!approvalEnabled \|\|[\s\S]*?publicationLocked/);
	assert.match(
		rfqDraft,
		/onInteractionLockChange\?\.\(\s*publicationState\.status === "loading" \|\|\s*executionState\.status === "loading",?\s*\)/,
	);
	assert.match(candidateCanvas, /disabled=\{rfqInteractionLocked\}/);
	assert.match(
		candidateCanvas,
		/onInteractionLockChange=\{setRfqInteractionLocked\}/,
	);
	assert.match(
		assistantWorkspace,
		/const resultsVisible =\s*hasResults && panelOpen && \(!isProcessing || changingAddress\)/,
	);
	assert.match(assistantWorkspace, /hidden=\{!resultsVisible\}/);
});

test("runtime parsing and stale-session guards fail closed before UI state mutation", () => {
	assert.match(sessionHook, /pricePreviewFromProto\(res\)/);
	assert.match(sessionHook, /invalidResponseFailure\(defaults\)/);
	assert.match(sessionHook, /stateRef\.current\.revisionId === revisionId/);
	assert.match(sessionHook, /code: "STALE_CONTEXT"/);
});

test("quality context remains server-owned and the price acknowledgement does not claim publication", () => {
	assert.doesNotMatch(
		rfqDraft,
		/BUYER_QUALITY_UNKNOWN|data-quality-state|品相狀態|品相未知狀態|以買家品相未知保存/,
	);
	assert.match(rfqDraft, /這次確認不包含候選名單、截止時間與通知設定/);
	assert.doesNotMatch(rfqDraft, /候選名單已固定|通知已排入處理/);
});

test("request or revision remounts price proof while candidate changes only return to the candidate view", () => {
	assert.match(candidateCanvas, /key=\{rfqDraftIdentity\}/);
	assert.match(
		candidateCanvas,
		/const rfqDraftIdentity = JSON\.stringify\(\[\s*requestId \?\? null,\s*revisionId \?\? null,/,
	);
	assert.match(
		candidateCanvas,
		/const candidateSelectionIdentity = JSON\.stringify/,
	);
	assert.match(
		candidateCanvas,
		/selectedCandidates\.map\(\(candidate\) => candidate\.candidateId\)\.sort\(\)/,
	);
	assert.match(
		sessionHook,
		/revisionChanged[\s\S]*?runId: null[\s\S]*?candidateSet: null/,
	);
	assert.match(rfqDraft, /clearDerivedPriceState/);
});

test("RFQ capability flags separately gate entry and approval", () => {
	assert.match(
		assistantWorkspace,
		/capabilities\.WEB_PROCUREMENT_RFQ_PRICE_RANGE_V1/,
	);
	assert.match(
		assistantWorkspace,
		/capabilities\.WEB_PROCUREMENT_RFQ_APPROVAL_V1/,
	);
	assert.match(candidateCanvas, /rfqDraftEnabled=\{rfqPriceRangeEnabled\}/);
	assert.match(candidateCanvas, /approvalEnabled=\{rfqApprovalEnabled\}/);
	assert.match(rfqDraft, /approvalEnabled &&/);
});

test("new loading, error and mobile states are styled", () => {
	for (const selector of [
		"assistant-rfq-guidance__loading",
		"assistant-rfq-guidance__error",
		"assistant-rfq-guidance__server-range",
	]) {
		assert.match(procurementCss, new RegExp(`\\.${selector}`), selector);
	}
	assert.match(procurementCss, /@media \(max-width: 640px\)/);
});

test("總額區間由伺服器供給，前端不自算也不補值", () => {
	assert.match(
		rfqDraft,
		/const total = preview\.quoteTotalRange;\s*if \(!total\) return null;/,
	);

	assert.match(rfqDraft, /formatBuyerAmount\(total\.lowerBoundAmount,/);
	assert.match(rfqDraft, /formatBuyerAmount\(total\.upperBoundAmount,/);
	assert.doesNotMatch(rfqDraft, /total\.quantity\s*\*|Number\(total\./);
	assert.doesNotMatch(rfqDraft, /quantityUnit:\s*"/);

	assert.match(priceContract, /quoteTotalRange: RfqQuoteTotalRange \| null;/);

	assert.match(procurementCss, /\.assistant-rfq-guidance__quote-total/);
});

test("A13：execute CTA 從 workspace 一路接到 RfqDraftFlow", () => {
	assert.match(
		assistantWorkspace,
		/onExecuteRfqPublication=\{[a-zA-Z.]*executeRfqPublication\}/,
	);
	assert.match(
		candidateCanvas,
		/onExecuteRfqPublication=\{onExecuteRfqPublication\}/,
	);
	assert.match(rfqDraft, /確認並送出邀請/);
});

test("A13：execute CTA 只在取得可執行核准後才存在，不是常駐 disabled", () => {
	assert.match(
		rfqDraft,
		/publicationState\.status === "success" \? \([\s\S]{0,900}?確認並送出邀請/,
	);
});

test("A13：發布結果面板有樣式", () => {
	assert.match(rfqDraft, /assistant-rfq-reconfirm__published/);
	assert.match(procurementCss, /assistant-rfq-reconfirm__published/);
});

test("A13：受眾只剩指定候選，沒有候選時 fail closed", () => {
	assert.match(rfqDraft, /const hasRecipients = candidates\.length > 0;/);
	assert.doesNotMatch(rfqDraft, /mode: "WISH_POOL"/);
	assert.doesNotMatch(rfqDraft, /radiogroup/);
	assert.match(rfqDraft, /!hasRecipients \|\|/);
	assert.doesNotMatch(rfqDraft, /audienceMode|WISH_POOL/);
});

test("回覆期限的輸入卡有對應樣式", () => {
	assert.match(rfqDraft, /assistant-rfq-reconfirm__deadline/);
	assert.match(procurementCss, /\.assistant-rfq-reconfirm__deadline/);
});

test("買家的補充說明進發布預覽的 client request id 指紋，而且不是 slot", () => {
	assert.match(priceContract, /export const BUYER_NOTE_MAX_LENGTH = 200;/);
	assert.match(publicationContract, /buyerNote: string;/);

	assert.match(rfqDraft, /maxLength=\{BUYER_NOTE_MAX_LENGTH\}/);
	assert.match(rfqDraft, /placeholder=\{t\("buyerNotePlaceholder"\)\}/);

	assert.match(rfqDraft, /buyerNote: buyerNote\.trim\(\),/);
	const runPublicationPreview = rfqDraft.slice(
		rfqDraft.indexOf("const runPublicationPreview = React.useCallback("),
	);
	const commandInput = runPublicationPreview.slice(
		runPublicationPreview.indexOf("const input = {"),
		runPublicationPreview.indexOf("const fingerprint = JSON.stringify(input);"),
	);
	assert.match(
		commandInput,
		/buyerNote/,
		"補充說明必須在 input 裡：fingerprint 由它算出來，" +
			"漏掉的話改了說明卻沿用同一個 clientRequestId，後端會把它當冪等重播而不寫入",
	);

	assert.match(rfqDraft, /\[\s*buyerNote,\s*candidateSetId,/);
});

test("補充說明只從輸入框來，不從對話抽取", () => {
	assert.doesNotMatch(
		sessionHook,
		/(?<!command\.)buyerNote(?!: command\.buyerNote)/,
		"session hook 只能把發布預覽 command 的 buyerNote 原樣轉給 RPC——它不是 slot、不經 LLM 抽取。" +
			"2026-08-17 移除的 spec 就是走那條路（backend #2476／website #498）",
	);
});

test("補充說明有樣式，且沒填時不畫空框", () => {
	assert.match(procurementCss, /\.assistant-rfq-snapshot__note \{/);
	assert.match(procurementCss, /\.assistant-rfq-snapshot__note-count \{/);
});
