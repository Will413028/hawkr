import assert from "node:assert/strict";
import { readdir, readFile } from "node:fs/promises";
import { join } from "node:path";
import test from "node:test";
import {
	AuditAction,
	AuditResult,
	Capability,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import {
	delegatedAuditActionGroups,
	isDelegatedRevokeReason,
	isDelegatedSessionId,
} from "../src/features/delegated-operations/governance";
import {
	auditActionText,
	auditResultText,
	capabilityText,
} from "../src/features/delegated-operations/labels";

test("sessionId 與撤銷理由的值域與後端一致", () => {
	assert.equal(isDelegatedSessionId("7494008076136087552"), true);
	for (const bad of ["", "abc", "-1", "1.5", "12345678901234567890"]) {
		assert.equal(isDelegatedSessionId(bad), false);
	}
	assert.equal(isDelegatedRevokeReason("誤選店家"), true);
	assert.equal(isDelegatedRevokeReason("   "), false);
	assert.equal(isDelegatedRevokeReason("a".repeat(201)), false);
	assert.equal(isDelegatedRevokeReason("含\u0007控制字元"), false);
});

test("案件編號是否必填只由被選中的原因決定，不看 preflight 的整體欄位", async () => {
	const dialog = await readFile(
		"src/features/delegated-operations/components/OperationPreflightDialog.tsx",
		"utf8",
	);
	assert.match(dialog, /selectedReason\?\.caseReferenceRequired === true/u);
	for (const line of dialog.split("\n")) {
		if (!/caseReferenceRequired/u.test(line)) continue;
		assert.doesNotMatch(
			line,
			/preflight[?.]*\.caseReferenceRequired/u,
			`preflight 的整體欄位不得參與必填判定：${line.trim()}`,
		);
	}
});

test("操作類型的分組涵蓋每一個動作各一次，且其他類放在最後", () => {
	const groups = delegatedAuditActionGroups();
	const seen = groups.flatMap((group) => group.actions);
	assert.equal(new Set(seen).size, seen.length);
	for (const action of [
		AuditAction.STOREFRONT_UPDATE,
		AuditAction.PRODUCT_DELETE,
		AuditAction.POST_SCHEDULE,
		AuditAction.ORDER_PII_REVEAL,
		AuditAction.MEDIA_UPLOAD,
		AuditAction.AUDIT_CORRECTION,
	]) {
		assert.ok(seen.includes(action), AuditAction[action]);
	}
	assert.equal(groups[groups.length - 1].resourceType, null);
	assert.deepEqual(groups[groups.length - 1].actions, [
		AuditAction.AUDIT_CORRECTION,
	]);
});

test("列舉的使用者面文字來自共用文案目錄，沒有手寫的對照表", async () => {
	assert.equal(capabilityText(Capability.PRODUCTS_DELETE), "刪除商品");
	assert.equal(auditResultText(AuditResult.REPLAYED), "重送（重播）");
	assert.equal(auditActionText(AuditAction.PRODUCT_PUBLISH), "上架商品");

	const labels = await readFile(
		"src/features/delegated-operations/labels.ts",
		"utf8",
	);
	assert.doesNotMatch(labels, /"products\.delete"|storefront\.read/u);
	assert.match(labels, /@hawkr\/ui-text\/keys/u);
});

test("治理介面全部走產生的 Connect client，沒有手寫的 REST 呼叫", async () => {
	const dirs = [
		"src/features/delegated-operations/components",
		"src/app/admin/delegated-operations",
	];
	const files: string[] = [];
	for (const dir of dirs) {
		for (const entry of await readdir(dir, { recursive: true })) {
			if (/\.tsx?$/u.test(entry)) files.push(join(dir, entry));
		}
	}
	assert.ok(files.length > 0);
	for (const file of files) {
		const source = await readFile(file, "utf8");
		assert.doesNotMatch(source, /\/api\/admin\/delegated-operations/u, file);
		assert.doesNotMatch(source, /services\/delegated-operations/u, file);
	}
});
