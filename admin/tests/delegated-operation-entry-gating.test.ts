import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import { PreflightDelegationResponseSchema } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import {
	Capability,
	DelegationReason,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { dom, mount, React, requireFromTest } from "./fixtures/dom-harness";

const h = React.createElement;
const OperationPreflightDialog = requireFromTest(
	"../src/features/delegated-operations/components/OperationPreflightDialog",
).default as unknown;

test("賣家列把入口永遠掛上去，原因只來自伺服器給的 delegationUnavailabilities，client 沒有本地判準", async () => {
	const page = await readFile("src/app/admin/merchants/page.tsx", "utf8");

	assert.doesNotMatch(
		page,
		/canStartDelegatedOperation && \(?\s*<MerchantOperationEntry/u,
		"入口又被包回條件渲染 ⇒ 不合格的列回到空白操作欄",
	);
	assert.match(page, /<MerchantOperationEntry/u);
	assert.match(page, /blockedReason=\{delegationBlockedReason\}/u);

	assert.match(
		page,
		/const delegationBlockedReason =\s*m\.delegationUnavailabilities\.length > 0\s*\?\s*unavailableLabels\(m\.delegationUnavailabilities\)\[0\]\s*:\s*undefined;/u,
		"原因不再來自 delegationUnavailabilities ⇒ client 又在自己推導",
	);
	assert.doesNotMatch(
		page,
		/StoreStatus\.|isSuspended|canStartDelegatedOperation|rowState\(m\)\.isActive\s*&&|lifecycleBlockedLabel|delegationBlockedLabel/u,
		"清單頁出現本地的代行資格判準",
	);
});

test("停用態有自己的中性樣式，且 hover／active 不再套到它身上", async () => {
	const css = await readFile(
		"src/styles/pages/DelegatedOperations.css",
		"utf8",
	);
	const ruleBody = (selector: string): string | undefined =>
		css
			.split("}")
			.find((chunk) => chunk.includes(`${selector} {`))
			?.split("{")[1];

	const disabled = ruleBody(".adm-operation-trigger:disabled");
	assert.ok(
		disabled,
		"沒有 .adm-operation-trigger:disabled ⇒ 停用按鈕沿用金色底，看起來仍可按",
	);
	assert.match(disabled, /cursor:\s*not-allowed/u);
	assert.doesNotMatch(
		disabled,
		/--hk-secondary/u,
		"停用態又用回金色 token ⇒ 與可按的入口分不出來",
	);

	for (const state of ["hover", "active"]) {
		assert.ok(
			ruleBody(`.adm-operation-trigger:${state}:not(:disabled)`),
			`.adm-operation-trigger:${state} 沒有排除 :disabled ⇒ 游標移過停用按鈕它會浮起來、換成可按的顏色`,
		);
	}
});

test("代行原因群組一進場就標示必選，與案件欄同一種寫法", async () => {
	const view = mount(
		h(OperationPreflightDialog, {
			preflight: create(PreflightDelegationResponseSchema, {
				allowed: true,
				target: {
					storeId: "2685914682",
					sellerAccountId: "2685914682",
					storeName: "陳記",
				},
				actor: { adminId: "2661027599", displayName: "alexischen" },
				reasonOptions: [
					{
						reason: DelegationReason.SELLER_REQUEST,
						caseReferenceRequired: false,
					},
				],
				capabilities: [Capability.STOREFRONT_READ],
				ttlSeconds: 600,
				idleSeconds: 900,
			}),
			requestedStoreId: "2685914682",
			onClose: () => {},
		}),
		createRouterTransport(() => {}),
	);
	await view.render({ settle: false });

	const legend = dom.window.document.querySelector(
		".adm-operation-reasons legend",
	);
	assert.ok(legend, "找不到代行原因群組的 legend");
	assert.match(
		legend.textContent ?? "",
		/（必選）/u,
		`代行原因沒有必填標示（legend 為「${legend.textContent}」）`,
	);
	assert.match(legend.textContent ?? "", /這次為什麼需要代行？/u);
});
