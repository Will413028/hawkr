import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { timestampDate } from "@bufbuild/protobuf/wkt";
import { CapabilityDescriptorSchema } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import {
	Capability,
	RiskLevel,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import {
	type DelegationCapabilityCatalog,
	delegationCapabilityDependencyClosure,
	delegationCapabilityRequiredBy,
	deselectDelegationCapability,
	isDelegationOperationReason,
	isDelegationSourceReference,
	missingDelegationCapabilityDependencies,
	selectDelegationCapability,
	toDelegationEffectiveUntil,
	toDelegationLocalDateTime,
	unknownDelegationCapabilities,
} from "../src/features/delegated-operations/authorization";
import { at } from "./fixtures/delegation-fixtures";

const C = Capability;
const descriptor = (
	capability: Capability,
	riskLevel: RiskLevel,
	dependsOn: Capability[] = [],
) => create(CapabilityDescriptorSchema, { capability, riskLevel, dependsOn });

const catalog: DelegationCapabilityCatalog = {
	capabilities: [
		descriptor(C.STOREFRONT_READ, RiskLevel.LOW),
		descriptor(C.STOREFRONT_WRITE, RiskLevel.MEDIUM, [C.STOREFRONT_READ]),
		descriptor(C.PRODUCTS_READ, RiskLevel.LOW),
		descriptor(C.PRODUCTS_WRITE, RiskLevel.MEDIUM, [C.PRODUCTS_READ]),
		descriptor(C.PRODUCTS_PUBLISH, RiskLevel.HIGH, [
			C.PRODUCTS_READ,
			C.PRODUCTS_WRITE,
		]),
		descriptor(C.POSTS_READ, RiskLevel.LOW),
		descriptor(C.POSTS_WRITE, RiskLevel.MEDIUM, [C.POSTS_READ]),
		descriptor(C.POSTS_PUBLISH, RiskLevel.HIGH, [C.POSTS_READ, C.POSTS_WRITE]),
		descriptor(C.ORDERS_READ, RiskLevel.HIGH),
		descriptor(C.MEDIA_UPLOAD, RiskLevel.LOW),
	],
};

test("勾選一項會連帶補上遞移依賴，且順序等同目錄順序", () => {
	assert.deepEqual(
		selectDelegationCapability(catalog, [], C.PRODUCTS_PUBLISH),
		[C.PRODUCTS_READ, C.PRODUCTS_WRITE, C.PRODUCTS_PUBLISH],
	);
	assert.deepEqual(
		delegationCapabilityDependencyClosure(catalog, C.POSTS_PUBLISH),
		[C.POSTS_READ, C.POSTS_WRITE],
	);
	assert.deepEqual(selectDelegationCapability(catalog, [], C.ORDERS_READ), [
		C.ORDERS_READ,
	]);
	assert.deepEqual(
		selectDelegationCapability(
			catalog,
			[C.PRODUCTS_READ, C.PRODUCTS_WRITE, C.PRODUCTS_PUBLISH],
			C.PRODUCTS_WRITE,
		),
		[C.PRODUCTS_READ, C.PRODUCTS_WRITE, C.PRODUCTS_PUBLISH],
	);
});

test("取消一項會連帶取消所有依賴它的項（遞移）", () => {
	const all = [C.PRODUCTS_READ, C.PRODUCTS_WRITE, C.PRODUCTS_PUBLISH];
	assert.deepEqual(
		deselectDelegationCapability(catalog, all, C.PRODUCTS_READ),
		[],
	);
	assert.deepEqual(
		deselectDelegationCapability(catalog, all, C.PRODUCTS_WRITE),
		[C.PRODUCTS_READ],
	);
	assert.deepEqual(
		deselectDelegationCapability(catalog, all, C.PRODUCTS_PUBLISH),
		[C.PRODUCTS_READ, C.PRODUCTS_WRITE],
	);
	assert.deepEqual(
		deselectDelegationCapability(
			catalog,
			[C.PRODUCTS_READ, C.POSTS_READ, C.POSTS_WRITE],
			C.POSTS_READ,
		),
		[C.PRODUCTS_READ],
	);
});

test("被連帶勾選的項要指得出是被誰要求的（勾選框據此停用）", () => {
	const required = delegationCapabilityRequiredBy(catalog, [
		C.PRODUCTS_READ,
		C.PRODUCTS_WRITE,
		C.PRODUCTS_PUBLISH,
	]);
	assert.deepEqual(required.get(C.PRODUCTS_READ), [
		C.PRODUCTS_WRITE,
		C.PRODUCTS_PUBLISH,
	]);
	assert.deepEqual(required.get(C.PRODUCTS_WRITE), [C.PRODUCTS_PUBLISH]);
	assert.equal(required.has(C.PRODUCTS_PUBLISH), false);
	assert.equal(
		delegationCapabilityRequiredBy(catalog, [C.ORDERS_READ]).size,
		0,
	);
});

test("送出前的閉包校驗擋下不完整組合，完整組合放行", () => {
	assert.deepEqual(
		missingDelegationCapabilityDependencies(catalog, [C.PRODUCTS_PUBLISH]),
		[C.PRODUCTS_READ, C.PRODUCTS_WRITE],
	);
	assert.deepEqual(
		missingDelegationCapabilityDependencies(catalog, [
			C.PRODUCTS_READ,
			C.PRODUCTS_WRITE,
			C.PRODUCTS_PUBLISH,
		]),
		[],
	);
	assert.deepEqual(missingDelegationCapabilityDependencies(catalog, []), []);
});

test("目錄認不得的能力被標出來而不是靜默丟掉", () => {
	assert.deepEqual(
		unknownDelegationCapabilities(catalog, [
			C.PRODUCTS_READ,
			C.PRODUCTS_DELETE,
		]),
		[C.PRODUCTS_DELETE],
	);
	assert.deepEqual(
		unknownDelegationCapabilities(catalog, [C.PRODUCTS_READ]),
		[],
	);
});

test("到期時間換算成 Timestamp，往返回到同一個本機輸入值", () => {
	assert.equal(toDelegationEffectiveUntil(""), null);
	assert.equal(toDelegationEffectiveUntil("   "), null);
	assert.equal(toDelegationEffectiveUntil("not-a-date"), null);
	const value = toDelegationEffectiveUntil("2026-12-31T23:59");
	assert.ok(value);
	assert.equal(
		timestampDate(value).getTime(),
		new Date("2026-12-31T23:59").getTime(),
	);
	assert.equal(toDelegationLocalDateTime(value), "2026-12-31T23:59");
	assert.equal(toDelegationLocalDateTime(undefined), "");
	assert.equal(toDelegationLocalDateTime(at(0)).length, 16);
});

test("依據編號沿用 chk_sda_source_reference：4–200 字且至少含一個數字", () => {
	assert.equal(isDelegationSourceReference("CT-2026-0188"), true);
	assert.equal(isDelegationSourceReference("賣家說要開通"), false);
	assert.equal(isDelegationSourceReference("A1"), false);
	assert.equal(isDelegationSourceReference(`${"9".repeat(201)}`), false);
	assert.equal(isDelegationOperationReason("協助上架"), true);
	assert.equal(isDelegationOperationReason("   "), false);
	assert.equal(isDelegationOperationReason("x".repeat(201)), false);
});

const AUTHORIZATION_FILES = [
	"src/features/delegated-operations/components/MerchantDelegationAuthorizationPanel.tsx",
	"src/features/delegated-operations/components/DelegationAuthorizationDialog.tsx",
	"src/features/delegated-operations/components/DelegationAuthorizationRevokeDialog.tsx",
];

test("授權面不維護第二份能力依賴表：一律吃後端下發的目錄", async () => {
	for (const file of AUTHORIZATION_FILES) {
		const source = await readFile(file, "utf8");
		assert.doesNotMatch(source, /CAPABILITY_DEPENDENCIES/u, file);
		assert.doesNotMatch(
			source,
			/Capability\.PRODUCTS_PUBLISH\]\s*:\s*\[/u,
			file,
		);
	}
	const authorization = await readFile(
		"src/features/delegated-operations/authorization.ts",
		"utf8",
	);
	for (const fn of [
		"delegationCapabilityDependencyClosure",
		"selectDelegationCapability",
		"deselectDelegationCapability",
		"delegationCapabilityRequiredBy",
		"missingDelegationCapabilityDependencies",
	]) {
		assert.match(
			authorization,
			new RegExp(
				`function ${fn}\\(\\s*catalog: DelegationCapabilityCatalog`,
				"u",
			),
			fn,
		);
	}
	assert.doesNotMatch(authorization, /CAPABILITY_DEPENDENCIES/u);
});

test("授權面對話框走共用 Dialog（modal 語意與 focus trap 在 Dialog 內）", async () => {
	for (const file of [
		"src/features/delegated-operations/components/DelegationAuthorizationDialog.tsx",
		"src/features/delegated-operations/components/DelegationAuthorizationRevokeDialog.tsx",
	]) {
		const source = await readFile(file, "utf8");
		assert.match(source, /<Dialog\b/u, file);
		assert.doesNotMatch(source, /role="dialog"/u, file);
	}
	const dialog = await readFile("src/components/UI/Dialog.tsx", "utf8");
	assert.match(dialog, /role="dialog"/u);
	assert.match(dialog, /aria-modal="true"/u);
	assert.match(dialog, /useEscapeKey/u);
	assert.match(dialog, /useFocusTrap\(dialogRef, true, isTopmost\)/u);
	assert.match(dialog, /useModalStack\(overlayRef, true\)/u);
});

test("撤回對話框必須在按下之前講出連帶中止的工作階段數", async () => {
	const source = await readFile(
		"src/features/delegated-operations/components/DelegationAuthorizationRevokeDialog.tsx",
		"utf8",
	);
	assert.match(source, /activeSessionCount/u);
	assert.match(source, /個進行中的代行工作階段/u);
	assert.match(source, /result\.revokedSessionIds\.length/u);
	assert.match(source, /const \[requestId, setRequestId\] = useState/u);
});

test("首次開通不預設全選，且沒有一鍵全選的捷徑", async () => {
	const source = await readFile(
		"src/features/delegated-operations/components/DelegationAuthorizationDialog.tsx",
		"utf8",
	);
	assert.match(
		source,
		/useState<Capability\[\]>\(\s*isUpdate && current \? \[\.\.\.current\.capabilities\] : \[\],\s*\)/u,
	);
	assert.match(source, /disabled=\{selected\.length === 0\}/u);
	assert.match(source, /請直接使用「撤回授權」/u);
	assert.doesNotMatch(
		source,
		/catalog\.capabilities\.map\(\(d\) => d\.capability\)/u,
	);
});
