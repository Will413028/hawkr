import {
	DELEGATED_AUDIT_RISK_LEVELS,
	type DelegatedAuditRiskLevel,
	isOneOf,
	isRecord,
	parseCountString,
	parseNullableText,
	parseNullableTimestamp,
	parseText,
	parseTimestamp,
} from "./governance";
import { isSafeOpaqueId } from "./policy";

export const DELEGATION_AUTHORIZATION_SOURCES = [
	"contract",
	"ticket",
	"platform_policy",
] as const;
export type DelegationAuthorizationSource =
	(typeof DELEGATION_AUTHORIZATION_SOURCES)[number];

export const DELEGATION_AUTHORIZATION_OUTCOMES = [
	"created",
	"reinstated",
] as const;
export type DelegationAuthorizationOutcome =
	(typeof DELEGATION_AUTHORIZATION_OUTCOMES)[number];

export const DELEGATION_AUTHORIZATION_MAX_PAGE_SIZE = 50;

export const DELEGATION_SOURCE_REFERENCE_MIN_LENGTH = 4;
export const DELEGATION_SOURCE_REFERENCE_MAX_LENGTH = 200;

export const DELEGATION_REASON_MAX_LENGTH = 200;

export interface DelegationCapabilityDescriptor {
	value: string;
	risk: DelegatedAuditRiskLevel;

	dependsOn: string[];
}

export interface DelegationCapabilityCatalog {
	capabilities: DelegationCapabilityDescriptor[];
}

export interface DelegationAuthorization {
	id: string;
	storeId: string;
	source: DelegationAuthorizationSource;
	sourceReference: string;
	grantedCapabilities: string[];
	effectiveFrom: string;

	effectiveUntil: string | null;
	approvedByAdminId: string;
	approvedByAdminName: string;
	approvedAt: string;
	revokedAt: string | null;
	revokedByAdminId: string | null;
	revokedByAdminName: string | null;
	revokeReason: string | null;

	effective: boolean;
	createdAt: string;
	updatedAt: string;
}

export interface DelegationAuthorizationScope {
	source: DelegationAuthorizationSource;
	sourceReference: string;
	grantedCapabilities: string[];

	effectiveUntil: string | null;
	operationReason: string;
}

export interface DelegationAuthorizationLookup {
	exists: boolean;
	authorization: DelegationAuthorization | null;

	activeSessionCount: number;
}

export interface DelegationAuthorizationGrant {
	authorization: DelegationAuthorization;
	outcome: DelegationAuthorizationOutcome;
}

export interface DelegationAuthorizationUpdate {
	authorization: DelegationAuthorization;
}

export interface DelegationAuthorizationRevocation {
	authorization: DelegationAuthorization;

	alreadyRevoked: boolean;

	revokedSessionIds: string[];
}

export interface DelegationAuthorizationHistoryEntry {
	id: string;
	authorizationId: string;
	storeId: string;
	action: string;

	actionLabel: string;
	actorAdminId: string;

	actorDisplayName: string;
	operationReason: string;
	source: string | null;
	sourceReference: string | null;
	capabilitiesBefore: string[];
	capabilitiesAfter: string[];
	effectiveUntilBefore: string | null;
	effectiveUntilAfter: string | null;
	createdAt: string;
}

export interface DelegationAuthorizationHistoryPage {
	records: DelegationAuthorizationHistoryEntry[];
	total: number;
	page: number;
	pageSize: number;
}

function parseCapabilityValue(value: unknown): string | null {
	const parsed = parseText(value, 64);
	return parsed === null || parsed.length === 0 ? null : parsed;
}

function parseCapabilityList(value: unknown): string[] | null {
	if (!Array.isArray(value)) return null;
	const parsed: string[] = [];
	const seen = new Set<string>();
	for (const raw of value) {
		const capability = parseCapabilityValue(raw);
		if (capability === null || seen.has(capability)) return null;
		seen.add(capability);
		parsed.push(capability);
	}
	return parsed;
}

export function parseDelegationCapabilityCatalog(
	value: unknown,
): DelegationCapabilityCatalog | null {
	if (!isRecord(value) || !Array.isArray(value.capabilities)) return null;
	const capabilities: DelegationCapabilityDescriptor[] = [];
	const seen = new Set<string>();
	for (const raw of value.capabilities) {
		if (!isRecord(raw)) return null;
		const descriptorValue = parseCapabilityValue(raw.value);
		const dependsOn = parseCapabilityList(raw.dependsOn);
		if (
			descriptorValue === null ||
			seen.has(descriptorValue) ||
			dependsOn === null ||
			!isOneOf(raw.risk, DELEGATED_AUDIT_RISK_LEVELS)
		) {
			return null;
		}
		seen.add(descriptorValue);
		capabilities.push({ value: descriptorValue, risk: raw.risk, dependsOn });
	}
	if (capabilities.length === 0) return null;
	for (const descriptor of capabilities) {
		for (const dependency of descriptor.dependsOn) {
			if (!seen.has(dependency)) return null;
		}
	}
	return { capabilities };
}

export function parseDelegationAuthorization(
	value: unknown,
): DelegationAuthorization | null {
	if (!isRecord(value)) return null;
	const sourceReference = parseText(
		value.sourceReference,
		DELEGATION_SOURCE_REFERENCE_MAX_LENGTH,
	);
	const grantedCapabilities = parseCapabilityList(value.grantedCapabilities);
	const effectiveFrom = parseTimestamp(value.effectiveFrom);
	const effectiveUntil = parseNullableTimestamp(value.effectiveUntil);
	const approvedByAdminName = parseText(value.approvedByAdminName, 160);
	const approvedAt = parseTimestamp(value.approvedAt);
	const revokedAt = parseNullableTimestamp(value.revokedAt);
	const revokedByAdminId = parseNullableText(value.revokedByAdminId, 64);
	const revokedByAdminName = parseNullableText(value.revokedByAdminName, 160);
	const revokeReason = parseNullableText(
		value.revokeReason,
		DELEGATION_REASON_MAX_LENGTH,
	);
	const createdAt = parseTimestamp(value.createdAt);
	const updatedAt = parseTimestamp(value.updatedAt);
	if (
		!isSafeOpaqueId(value.id) ||
		!isSafeOpaqueId(value.storeId) ||
		!isOneOf(value.source, DELEGATION_AUTHORIZATION_SOURCES) ||
		sourceReference === null ||
		sourceReference.length === 0 ||
		grantedCapabilities === null ||
		grantedCapabilities.length === 0 ||
		effectiveFrom === null ||
		!effectiveUntil.ok ||
		!isSafeOpaqueId(value.approvedByAdminId) ||
		approvedByAdminName === null ||
		approvedAt === null ||
		!revokedAt.ok ||
		!revokedByAdminId.ok ||
		!revokedByAdminName.ok ||
		!revokeReason.ok ||
		typeof value.effective !== "boolean" ||
		createdAt === null ||
		updatedAt === null
	) {
		return null;
	}
	return {
		id: value.id,
		storeId: value.storeId,
		source: value.source,
		sourceReference,
		grantedCapabilities,
		effectiveFrom,
		effectiveUntil: effectiveUntil.value,
		approvedByAdminId: value.approvedByAdminId,
		approvedByAdminName,
		approvedAt,
		revokedAt: revokedAt.value,
		revokedByAdminId: revokedByAdminId.value,
		revokedByAdminName: revokedByAdminName.value,
		revokeReason: revokeReason.value,
		effective: value.effective,
		createdAt,
		updatedAt,
	};
}

export function parseDelegationAuthorizationLookup(
	value: unknown,
): DelegationAuthorizationLookup | null {
	if (!isRecord(value) || typeof value.exists !== "boolean") return null;
	const activeSessionCount = parseCountString(value.activeSessionCount);
	if (activeSessionCount === null) return null;
	if (!value.exists) {
		if (value.authorization !== null && value.authorization !== undefined) {
			return null;
		}
		return { exists: false, authorization: null, activeSessionCount };
	}
	const authorization = parseDelegationAuthorization(value.authorization);
	if (!authorization) return null;
	return { exists: true, authorization, activeSessionCount };
}

export function parseDelegationAuthorizationGrant(
	value: unknown,
): DelegationAuthorizationGrant | null {
	if (!isRecord(value)) return null;
	const authorization = parseDelegationAuthorization(value.authorization);
	if (
		!authorization ||
		!isOneOf(value.outcome, DELEGATION_AUTHORIZATION_OUTCOMES)
	) {
		return null;
	}
	return { authorization, outcome: value.outcome };
}

export function parseDelegationAuthorizationUpdate(
	value: unknown,
): DelegationAuthorizationUpdate | null {
	if (!isRecord(value)) return null;
	const authorization = parseDelegationAuthorization(value.authorization);
	return authorization ? { authorization } : null;
}

export function parseDelegationAuthorizationRevocation(
	value: unknown,
): DelegationAuthorizationRevocation | null {
	if (!isRecord(value) || typeof value.alreadyRevoked !== "boolean")
		return null;
	const authorization = parseDelegationAuthorization(value.authorization);
	if (!authorization) return null;
	const ids =
		value.revokedSessionIds === null || value.revokedSessionIds === undefined
			? []
			: value.revokedSessionIds;
	if (!Array.isArray(ids)) return null;
	const revokedSessionIds: string[] = [];
	for (const raw of ids) {
		if (!isSafeOpaqueId(raw)) return null;
		revokedSessionIds.push(raw);
	}
	if (value.alreadyRevoked && revokedSessionIds.length > 0) return null;
	return {
		authorization,
		alreadyRevoked: value.alreadyRevoked,
		revokedSessionIds,
	};
}

export function parseDelegationAuthorizationHistoryEntry(
	value: unknown,
): DelegationAuthorizationHistoryEntry | null {
	if (!isRecord(value)) return null;
	const action = parseText(value.action, 60);
	const actionLabel = parseText(value.actionLabel, 60);
	const actorDisplayName = parseText(value.actorDisplayName, 160);
	const operationReason = parseText(
		value.operationReason,
		DELEGATION_REASON_MAX_LENGTH,
	);
	const source = parseNullableText(value.source, 32);
	const sourceReference = parseNullableText(
		value.sourceReference,
		DELEGATION_SOURCE_REFERENCE_MAX_LENGTH,
	);
	const capabilitiesBefore = parseCapabilityList(
		value.capabilitiesBefore ?? [],
	);
	const capabilitiesAfter = parseCapabilityList(value.capabilitiesAfter ?? []);
	const effectiveUntilBefore = parseNullableTimestamp(
		value.effectiveUntilBefore,
	);
	const effectiveUntilAfter = parseNullableTimestamp(value.effectiveUntilAfter);
	const createdAt = parseTimestamp(value.createdAt);
	if (
		!isSafeOpaqueId(value.id) ||
		!isSafeOpaqueId(value.authorizationId) ||
		!isSafeOpaqueId(value.storeId) ||
		action === null ||
		action.length === 0 ||
		actionLabel === null ||
		!isSafeOpaqueId(value.actorAdminId) ||
		actorDisplayName === null ||
		operationReason === null ||
		!source.ok ||
		!sourceReference.ok ||
		capabilitiesBefore === null ||
		capabilitiesAfter === null ||
		!effectiveUntilBefore.ok ||
		!effectiveUntilAfter.ok ||
		createdAt === null
	) {
		return null;
	}
	return {
		id: value.id,
		authorizationId: value.authorizationId,
		storeId: value.storeId,
		action,
		actionLabel,
		actorAdminId: value.actorAdminId,
		actorDisplayName,
		operationReason,
		source: source.value,
		sourceReference: sourceReference.value,
		capabilitiesBefore,
		capabilitiesAfter,
		effectiveUntilBefore: effectiveUntilBefore.value,
		effectiveUntilAfter: effectiveUntilAfter.value,
		createdAt,
	};
}

export function parseDelegationAuthorizationHistoryPage(
	value: unknown,
): DelegationAuthorizationHistoryPage | null {
	if (!isRecord(value) || !Array.isArray(value.records)) return null;
	const total = parseCountString(value.total);
	const page = parseCountString(value.page);
	const pageSize = parseCountString(value.pageSize);
	if (
		total === null ||
		page === null ||
		pageSize === null ||
		page < 1 ||
		pageSize < 1 ||
		pageSize > DELEGATION_AUTHORIZATION_MAX_PAGE_SIZE
	) {
		return null;
	}
	const records: DelegationAuthorizationHistoryEntry[] = [];
	for (const raw of value.records) {
		const entry = parseDelegationAuthorizationHistoryEntry(raw);
		if (!entry) return null;
		records.push(entry);
	}
	return { records, total, page, pageSize };
}

function directDependencies(
	catalog: DelegationCapabilityCatalog,
): Map<string, string[]> {
	return new Map(
		catalog.capabilities.map((descriptor) => [
			descriptor.value,
			descriptor.dependsOn,
		]),
	);
}

function orderByCatalog(
	catalog: DelegationCapabilityCatalog,
	values: Iterable<string>,
): string[] {
	const wanted = new Set(values);
	const ordered = catalog.capabilities
		.map((descriptor) => descriptor.value)
		.filter((value) => wanted.has(value));
	const extras = [...wanted].filter((value) => !ordered.includes(value)).sort();
	return [...ordered, ...extras];
}

export function delegationCapabilityDependencyClosure(
	catalog: DelegationCapabilityCatalog,
	value: string,
): string[] {
	const deps = directDependencies(catalog);
	const visited = new Set<string>();
	const stack = [...(deps.get(value) ?? [])];
	while (stack.length > 0) {
		const current = stack.pop() as string;
		if (current === value || visited.has(current)) continue;
		visited.add(current);
		stack.push(...(deps.get(current) ?? []));
	}
	return orderByCatalog(catalog, visited);
}

export function selectDelegationCapability(
	catalog: DelegationCapabilityCatalog,
	selected: readonly string[],
	value: string,
): string[] {
	return orderByCatalog(catalog, [
		...selected,
		value,
		...delegationCapabilityDependencyClosure(catalog, value),
	]);
}

export function deselectDelegationCapability(
	catalog: DelegationCapabilityCatalog,
	selected: readonly string[],
	value: string,
): string[] {
	const remaining = new Set(selected);
	remaining.delete(value);
	for (const candidate of [...remaining]) {
		if (
			delegationCapabilityDependencyClosure(catalog, candidate).includes(value)
		) {
			remaining.delete(candidate);
		}
	}
	return orderByCatalog(catalog, remaining);
}

export function delegationCapabilityRequiredBy(
	catalog: DelegationCapabilityCatalog,
	selected: readonly string[],
): Map<string, string[]> {
	const chosen = orderByCatalog(catalog, selected);
	const required = new Map<string, string[]>();
	for (const candidate of chosen) {
		const dependents = chosen.filter(
			(other) =>
				other !== candidate &&
				delegationCapabilityDependencyClosure(catalog, other).includes(
					candidate,
				),
		);
		if (dependents.length > 0) required.set(candidate, dependents);
	}
	return required;
}

export function missingDelegationCapabilityDependencies(
	catalog: DelegationCapabilityCatalog,
	selected: readonly string[],
): string[] {
	const chosen = new Set(selected);
	const missing = new Set<string>();
	for (const capability of chosen) {
		for (const dependency of delegationCapabilityDependencyClosure(
			catalog,
			capability,
		)) {
			if (!chosen.has(dependency)) missing.add(dependency);
		}
	}
	return orderByCatalog(catalog, missing);
}

export function unknownDelegationCapabilities(
	catalog: DelegationCapabilityCatalog,
	selected: readonly string[],
): string[] {
	const known = new Set(catalog.capabilities.map((d) => d.value));
	return [...new Set(selected)].filter((value) => !known.has(value)).sort();
}

export function toDelegationEffectiveUntil(local: string): string | null {
	if (!local.trim()) return null;
	const parsed = new Date(local);
	if (Number.isNaN(parsed.getTime())) return null;
	return parsed.toISOString().replace(/\.\d{3}Z$/u, "Z");
}

export function toDelegationLocalDateTime(iso: string | null): string {
	if (!iso) return "";
	const parsed = new Date(iso);
	if (Number.isNaN(parsed.getTime())) return "";
	const offset = parsed.getTime() - parsed.getTimezoneOffset() * 60_000;
	return new Date(offset).toISOString().slice(0, 16);
}

export function isDelegationSourceReference(value: string): boolean {
	const trimmed = value.trim();
	const length = [...trimmed].length;
	return (
		length >= DELEGATION_SOURCE_REFERENCE_MIN_LENGTH &&
		length <= DELEGATION_SOURCE_REFERENCE_MAX_LENGTH &&
		/\d/u.test(trimmed)
	);
}

export function isDelegationOperationReason(value: string): boolean {
	const length = [...value.trim()].length;
	return length >= 1 && length <= DELEGATION_REASON_MAX_LENGTH;
}

export const DELEGATION_AUTHORIZATION_ERROR_MESSAGES: Record<number, string> = {
	401: "管理員登入已失效，請重新登入後再試。",
	9260: "送出的內容不符合授權設定的格式要求，請檢查後重試。",
	9261: "管理員登入狀態已失效，請重新登入後再試。",
	9264: "這家店的代行授權已撤回或已到期，請改用「重新開通」。",
	9277: "找不到這個代行工作階段：它可能已經結束或被撤銷，也可能 ID 有誤。請回代行紀錄列表重新選取。",
	9280: "代行營運服務暫時無法使用，請稍後再試。",
	9285: "這家店已有有效的代行授權，請改用「調整授權範圍」。",
	9286: "這家店尚未開通代行授權，請先於「代行授權」分頁開通。",
	9287: "所選能力的相依關係不完整：選擇編輯或發布時必須同時包含對應的檢視權限。",
	9288: "你的管理員帳號不在代行營運的允許名單內。",
	9289: "代行營運服務的設定有誤，重試不會改善。請聯絡技術人員並附上這個畫面的時間。",
	9290: "這個資源已經是你要求的狀態，不需要再改一次。請重新整理確認。",
	9291: "這個環境尚未啟用代行營運功能。這與店家和你的權限無關，請洽維運確認設定。",
};

export function delegationAuthorizationErrorMessage(
	code: number | string | undefined,
	fallback: string,
): string {
	if (
		typeof code === "number" &&
		DELEGATION_AUTHORIZATION_ERROR_MESSAGES[code]
	) {
		return DELEGATION_AUTHORIZATION_ERROR_MESSAGES[code];
	}
	return fallback;
}
