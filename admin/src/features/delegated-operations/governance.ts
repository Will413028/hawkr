import { hasAsciiControlCharacters, isSafeOpaqueId } from "./policy";

export const DELEGATED_AUDIT_RESULTS = [
	"SUCCEEDED",
	"FAILED",
	"PENDING",
	"REPLAYED",
] as const;
export type DelegatedAuditResult = (typeof DELEGATED_AUDIT_RESULTS)[number];

export const DELEGATED_AUDIT_RESOURCE_TYPES = [
	"storefront",
	"product",
	"post",
	"order",
	"media",
] as const;
export type DelegatedAuditResourceType =
	(typeof DELEGATED_AUDIT_RESOURCE_TYPES)[number];

export const DELEGATED_AUDIT_RISK_LEVELS = ["low", "medium", "high"] as const;
export type DelegatedAuditRiskLevel =
	(typeof DELEGATED_AUDIT_RISK_LEVELS)[number];

export const DELEGATED_AUDIT_ACTIONS = [
	"STOREFRONT_UPDATE",
	"STOREFRONT_LOGO_UPDATE",
	"STOREFRONT_COVER_UPDATE",
	"PRODUCT_CREATE",
	"PRODUCT_UPDATE",
	"PRODUCT_PUBLISH",
	"PRODUCT_UNPUBLISH",
	"PRODUCT_BATCH_UNPUBLISH",
	"PRODUCT_DELETE",
	"PRODUCT_STOCK_ADJUST",
	"PRODUCT_STOCK_SET",
	"PRODUCT_DRAFT",
	"POST_CREATE",
	"POST_UPDATE",
	"POST_PUBLISH",
	"POST_UNPUBLISH",
	"POST_SCHEDULE",
	"ORDER_PII_REVEAL",
	"STOREFRONT_READ",
	"PRODUCT_READ",
	"POST_READ",
	"ORDER_READ",
	"AUDIT_CORRECTION",
	"MEDIA_UPLOAD",
] as const;
export type DelegatedAuditAction = (typeof DELEGATED_AUDIT_ACTIONS)[number];

export const DELEGATED_SESSION_STATUSES = [
	"active",
	"expired",
	"revoked",
] as const;
export type DelegatedSessionStatus =
	(typeof DELEGATED_SESSION_STATUSES)[number];

export const DELEGATED_AUDIT_MAX_PAGE_SIZE = 50;

export interface DelegatedAuditActor {
	adminId: string;
	displayName: string;
}

export interface DelegatedAuditTarget {
	storeId: string;
	sellerAccountId: string;
	storeName: string;
}

export interface DelegatedChangedField {
	field: string;
	label: string;
	before: string;
	after: string;
}

export interface DelegatedAuditLogEntry {
	auditLogId: string;
	createdAt: string;
	confirmedAt: string | null;
	actor: DelegatedAuditActor;
	target: DelegatedAuditTarget;
	action: string;
	actionLabel: string;
	riskLevel: DelegatedAuditRiskLevel;
	capability: string;
	resourceType: DelegatedAuditResourceType;
	resourceId: string;
	resourceName: string;
	resourceImageKey: string;
	reasonCode: string;
	reasonLabel: string;
	caseReference: string;
	result: DelegatedAuditResult;
	bizCode: number;

	bizCodeLabel: string;
	resourceVersionBefore: string;
	resourceVersionAfter: string;
	changedFields: DelegatedChangedField[];
	correlationId: string;
	requestId: string;
	idempotencyKey: string;
	origin: string;

	userAgent: string;
}

export interface DelegatedAuditLogPage {
	records: DelegatedAuditLogEntry[];
	total: number;
	page: number;
	pageSize: number;
}

export interface DelegatedSessionReport {
	sessionId: string;
	displayCode: string;
	target: DelegatedAuditTarget;
	actor: DelegatedAuditActor;
	issuedAt: string;
	endedAt: string | null;
	durationSeconds: number;
	status: DelegatedSessionStatus;
	operationCount: number;
	riskOperationCount: number;

	pendingAuditCount: number;
	session: {
		reason: DelegatedSessionReason;
		caseReference: string;
	};

	fulfillmentActionCount: number;
	financeActionCount: number;

	auditRetentionDays: number;

	revokedAt: string | null;
	revokedByAdminId: string | null;
	revokedByAdminDisplayName: string | null;
	revokeReason: string | null;
}

export interface DelegatedSessionRevocation {
	sessionId: string;
	status: DelegatedSessionStatus;
	revision: number;

	revokedAt: string;
}

export interface DelegatedAuditLogQuery {
	page: number;
	pageSize: number;
	action: DelegatedAuditAction | "";
	resourceType: DelegatedAuditResourceType | "";
	result: DelegatedAuditResult | "";
	dateFrom: string;
	dateTo: string;
}

export interface DelegatedAllAuditLogQuery extends DelegatedAuditLogQuery {
	actorAdminId: string;
	storeId: string;
}

type UnknownRecord = Record<string, unknown>;

export function isRecord(value: unknown): value is UnknownRecord {
	return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function isDelegatedNumericId(value: unknown): value is string {
	return typeof value === "string" && /^\d{1,19}$/u.test(value);
}

export function isDelegatedSessionId(value: unknown): value is string {
	return isDelegatedNumericId(value);
}

export function isDelegatedDisplayCode(value: unknown): value is string {
	return typeof value === "string" && /^OPS-[0-9A-Z]{13}$/u.test(value);
}

export type DelegatedLookupIntent =
	| { kind: "session"; sessionId: string }
	| { kind: "displayCode"; displayCode: string }
	| { kind: "invalid" };

export function resolveDelegatedLookup(raw: string): DelegatedLookupIntent {
	const trimmed = raw.trim();
	const upper = trimmed.toUpperCase();
	if (isDelegatedSessionId(trimmed)) {
		return { kind: "session", sessionId: trimmed };
	}
	if (isDelegatedDisplayCode(upper)) {
		return { kind: "displayCode", displayCode: upper };
	}
	return { kind: "invalid" };
}

export function isDelegatedRevokeReason(value: unknown): value is string {
	return (
		typeof value === "string" &&
		value.trim().length >= 1 &&
		[...value.trim()].length <= 200 &&
		!hasAsciiControlCharacters(value)
	);
}

export function parseTimestamp(value: unknown): string | null {
	if (
		typeof value !== "string" ||
		!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,3})?Z$/u.test(value) ||
		!Number.isFinite(Date.parse(value))
	) {
		return null;
	}
	return value;
}

export function parseNullableTimestamp(value: unknown): {
	ok: boolean;
	value: string | null;
} {
	if (value === null || value === undefined) return { ok: true, value: null };
	const parsed = parseTimestamp(value);
	return parsed === null
		? { ok: false, value: null }
		: { ok: true, value: parsed };
}

export function parseCountString(value: unknown): number | null {
	if (typeof value === "number") {
		return Number.isSafeInteger(value) && value >= 0 ? value : null;
	}
	if (typeof value !== "string" || !/^\d{1,15}$/u.test(value)) return null;
	const parsed = Number(value);
	return Number.isSafeInteger(parsed) ? parsed : null;
}

export function parseText(value: unknown, maxLength: number): string | null {
	if (typeof value !== "string" || value.length > maxLength) return null;
	return hasAsciiControlCharacters(value) ? null : value;
}

export function parseNullableText(
	value: unknown,
	maxLength: number,
): { ok: boolean; value: string | null } {
	if (value === null || value === undefined) return { ok: true, value: null };
	const parsed = parseText(value, maxLength);
	return parsed === null
		? { ok: false, value: null }
		: { ok: true, value: parsed };
}

function parseAuditActor(value: unknown): DelegatedAuditActor | null {
	if (!isRecord(value)) return null;
	const displayName = parseText(value.displayName, 160);
	if (!isSafeOpaqueId(value.adminId) || displayName === null) return null;
	return { adminId: value.adminId, displayName };
}

function parseAuditTarget(value: unknown): DelegatedAuditTarget | null {
	if (!isRecord(value)) return null;
	const storeName = parseText(value.storeName, 160);
	if (
		!isSafeOpaqueId(value.storeId) ||
		!isSafeOpaqueId(value.sellerAccountId) ||
		storeName === null
	) {
		return null;
	}
	return {
		storeId: value.storeId,
		sellerAccountId: value.sellerAccountId,
		storeName,
	};
}

function parseChangedFields(value: unknown): DelegatedChangedField[] | null {
	if (value === null || value === undefined) return [];
	if (!Array.isArray(value)) return null;
	const parsed: DelegatedChangedField[] = [];
	for (const raw of value) {
		if (!isRecord(raw)) return null;
		const field = parseText(raw.field, 60);
		const label = parseText(raw.label, 60);
		const before = parseText(raw.before, 400);
		const after = parseText(raw.after, 400);
		if (
			field === null ||
			field.length === 0 ||
			label === null ||
			before === null ||
			after === null
		) {
			return null;
		}
		parsed.push({ field, label, before, after });
	}
	return parsed;
}

export function isOneOf<T extends string>(
	value: unknown,
	allowed: readonly T[],
): value is T {
	return (
		typeof value === "string" && (allowed as readonly string[]).includes(value)
	);
}

export function parseDelegatedAuditLogEntry(
	value: unknown,
): DelegatedAuditLogEntry | null {
	if (!isRecord(value)) return null;
	const actor = parseAuditActor(value.actor);
	const target = parseAuditTarget(value.target);
	const createdAt = parseTimestamp(value.createdAt);
	const confirmedAt = parseNullableTimestamp(value.confirmedAt);
	const caseReference = parseText(value.caseReference, 200);
	const changedFields = parseChangedFields(value.changedFields);
	const actionLabel = parseText(value.actionLabel, 60);
	const bizCodeLabel = parseNullableText(value.bizCodeLabel, 400);
	const resourceName = parseText(value.resourceName, 160);
	const resourceImageKey = parseText(value.resourceImageKey, 255);
	const reasonCode = parseText(value.reasonCode, 40);
	const reasonLabel = parseText(value.reasonLabel, 60);
	const userAgent = parseText(value.userAgent, 512);
	const idempotencyKey = parseText(value.idempotencyKey, 160);
	const requestId = parseText(value.requestId, 64);
	const correlationId = parseText(value.correlationId, 64);
	const origin = parseText(value.origin, 20);
	const resourceId = parseText(value.resourceId, 64);
	const versionBefore = parseText(value.resourceVersionBefore, 32);
	const versionAfter = parseText(value.resourceVersionAfter, 32);
	if (
		!isSafeOpaqueId(value.auditLogId) ||
		!actor ||
		!target ||
		createdAt === null ||
		!confirmedAt.ok ||
		caseReference === null ||
		!bizCodeLabel.ok ||
		changedFields === null ||
		actionLabel === null ||
		resourceName === null ||
		resourceImageKey === null ||
		reasonCode === null ||
		reasonLabel === null ||
		userAgent === null ||
		idempotencyKey === null ||
		requestId === null ||
		correlationId === null ||
		origin === null ||
		resourceId === null ||
		versionBefore === null ||
		versionAfter === null ||
		!isOneOf(value.action, DELEGATED_AUDIT_ACTIONS) ||
		!isOneOf(value.riskLevel, DELEGATED_AUDIT_RISK_LEVELS) ||
		!isOneOf(value.resourceType, DELEGATED_AUDIT_RESOURCE_TYPES) ||
		!isOneOf(value.result, DELEGATED_AUDIT_RESULTS) ||
		typeof value.capability !== "string" ||
		!Number.isSafeInteger(value.bizCode)
	) {
		return null;
	}
	return {
		auditLogId: value.auditLogId,
		createdAt,
		confirmedAt: confirmedAt.value,
		actor,
		target,
		action: value.action,
		actionLabel,
		riskLevel: value.riskLevel,
		capability: value.capability,
		resourceType: value.resourceType,
		resourceId,
		resourceName,
		resourceImageKey,
		reasonCode,
		reasonLabel,
		caseReference,
		result: value.result,
		bizCode: value.bizCode as number,
		bizCodeLabel: bizCodeLabel.value ?? "",
		resourceVersionBefore: versionBefore,
		resourceVersionAfter: versionAfter,
		changedFields,
		correlationId,
		requestId,
		idempotencyKey,
		origin,
		userAgent,
	};
}

export function parseDelegatedAuditLogPage(
	value: unknown,
): DelegatedAuditLogPage | null {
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
		pageSize > DELEGATED_AUDIT_MAX_PAGE_SIZE
	) {
		return null;
	}
	const records: DelegatedAuditLogEntry[] = [];
	for (const raw of value.records) {
		const entry = parseDelegatedAuditLogEntry(raw);
		if (!entry) return null;
		records.push(entry);
	}
	return { records, total, page, pageSize };
}

export function parseDelegatedSessionReport(
	value: unknown,
): DelegatedSessionReport | null {
	if (!isRecord(value)) return null;
	const target = parseAuditTarget(value.target);
	const actor = parseAuditActor(value.actor);
	const session = isRecord(value.session) ? value.session : null;
	const sessionReason = session ? parseSessionReason(session.reason) : null;
	const sessionCaseReference = session
		? parseText(session.caseReference, 200)
		: null;
	const issuedAt = parseTimestamp(value.issuedAt);
	const endedAt = parseNullableTimestamp(value.endedAt);
	const displayCode = parseText(value.displayCode, 40);
	const durationSeconds = parseCountString(value.durationSeconds);
	const operationCount = parseCountString(value.operationCount);
	const riskOperationCount = parseCountString(value.riskOperationCount);
	const pendingAuditCount = parseCountString(value.pendingAuditCount);
	const fulfillmentActionCount = parseCountString(value.fulfillmentActionCount);
	const financeActionCount = parseCountString(value.financeActionCount);
	const auditRetentionDays = parseCountString(value.auditRetentionDays);
	const revokedAt = parseNullableTimestamp(value.revokedAt);
	const revokedByAdminId = parseNullableText(value.revokedByAdminId, 128);
	const revokedByAdminDisplayName = parseNullableText(
		value.revokedByAdminDisplayName,
		160,
	);
	const revokeReason = parseNullableText(value.revokeReason, 200);
	if (
		!isDelegatedSessionId(value.sessionId) ||
		!target ||
		!actor ||
		!session ||
		!sessionReason ||
		sessionCaseReference === null ||
		issuedAt === null ||
		!endedAt.ok ||
		displayCode === null ||
		displayCode.length === 0 ||
		durationSeconds === null ||
		operationCount === null ||
		riskOperationCount === null ||
		pendingAuditCount === null ||
		fulfillmentActionCount === null ||
		financeActionCount === null ||
		auditRetentionDays === null ||
		auditRetentionDays < 1 ||
		!revokedAt.ok ||
		!revokedByAdminId.ok ||
		!revokedByAdminDisplayName.ok ||
		!revokeReason.ok ||
		!isOneOf(value.status, DELEGATED_SESSION_STATUSES)
	) {
		return null;
	}
	return {
		sessionId: value.sessionId,
		displayCode,
		target,
		actor,
		issuedAt,
		endedAt: endedAt.value,
		durationSeconds,
		status: value.status,
		operationCount,
		riskOperationCount,
		pendingAuditCount,
		session: {
			reason: sessionReason,
			caseReference: sessionCaseReference,
		},
		fulfillmentActionCount,
		financeActionCount,
		auditRetentionDays,
		revokedAt: revokedAt.value,
		revokedByAdminId: revokedByAdminId.value,
		revokedByAdminDisplayName: revokedByAdminDisplayName.value,
		revokeReason: revokeReason.value,
	};
}

export function parseDelegatedSessionRevocation(
	value: unknown,
): DelegatedSessionRevocation | null {
	if (!isRecord(value)) return null;
	const revokedAt = parseTimestamp(value.revokedAt);
	if (
		!isDelegatedSessionId(value.sessionId) ||
		revokedAt === null ||
		!isOneOf(value.status, DELEGATED_SESSION_STATUSES) ||
		!Number.isSafeInteger(value.revision) ||
		(value.revision as number) < 0
	) {
		return null;
	}
	return {
		sessionId: value.sessionId,
		status: value.status,
		revision: value.revision as number,
		revokedAt,
	};
}

export function buildDelegatedAuditLogSearch(
	query: Partial<DelegatedAuditLogQuery>,
): URLSearchParams {
	const search = new URLSearchParams();
	search.set("page", String(query.page && query.page > 0 ? query.page : 1));
	const pageSize =
		query.pageSize && query.pageSize > 0
			? Math.min(query.pageSize, DELEGATED_AUDIT_MAX_PAGE_SIZE)
			: 20;
	search.set("page_size", String(pageSize));
	if (isOneOf(query.action, DELEGATED_AUDIT_ACTIONS)) {
		search.set("action", query.action);
	}
	if (isOneOf(query.resourceType, DELEGATED_AUDIT_RESOURCE_TYPES)) {
		search.set("resource_type", query.resourceType);
	}
	if (isOneOf(query.result, DELEGATED_AUDIT_RESULTS)) {
		search.set("result", query.result);
	}
	if (query.dateFrom) search.set("date_from", query.dateFrom);
	if (query.dateTo) search.set("date_to", query.dateTo);
	return search;
}

export interface DelegatedSessionReason {
	code: string;
	label: string;
}

export interface DelegatedOperationSessionRecord {
	sessionId: string;
	displayCode: string;
	target: DelegatedAuditTarget;
	actor: DelegatedAuditActor;
	reason: DelegatedSessionReason;
	caseReference: string;
	capabilities: string[];
	issuedAt: string;
	expiresAt: string;
	endedAt: string | null;

	status: DelegatedSessionStatus;
	revokedAt: string | null;
	revokedByAdminId: string | null;
	revokedByAdminDisplayName: string | null;
	revokeReason: string | null;
}

export interface DelegatedOperationSessionPage {
	records: DelegatedOperationSessionRecord[];
	total: number;
	page: number;
	pageSize: number;
}

export interface DelegatedSessionListQuery {
	page: number;
	pageSize: number;
	actorAdminId: string;
	storeId: string;
	displayCode: string;
	dateFrom: string;
	dateTo: string;
}

function parseSessionReason(value: unknown): DelegatedSessionReason | null {
	if (!isRecord(value)) return null;
	const code = parseText(value.code, 40);
	const label = parseText(value.label, 60);
	if (code === null || code.length === 0 || label === null) return null;
	return { code, label };
}

function parseSessionCapabilities(value: unknown): string[] | null {
	if (!Array.isArray(value)) return null;
	const parsed: string[] = [];
	for (const raw of value) {
		const capability = parseText(raw, 64);
		if (capability === null || capability.length === 0) return null;
		parsed.push(capability);
	}
	return parsed;
}

export function parseDelegatedOperationSessionRecord(
	value: unknown,
): DelegatedOperationSessionRecord | null {
	if (!isRecord(value)) return null;
	const target = parseAuditTarget(value.target);
	const actor = parseAuditActor(value.actor);
	const reason = parseSessionReason(value.reason);
	const capabilities = parseSessionCapabilities(value.capabilities);
	const displayCode = parseText(value.displayCode, 40);
	const issuedAt = parseTimestamp(value.issuedAt);
	const expiresAt = parseTimestamp(value.expiresAt);
	const endedAt = parseNullableTimestamp(value.endedAt);
	const revokedAt = parseNullableTimestamp(value.revokedAt);
	const caseReference = parseText(value.caseReference, 200);
	const revokedByAdminId = parseNullableText(value.revokedByAdminId, 128);
	const revokedByAdminDisplayName = parseNullableText(
		value.revokedByAdminDisplayName,
		160,
	);
	const revokeReason = parseNullableText(value.revokeReason, 200);
	if (
		!isDelegatedSessionId(value.sessionId) ||
		!target ||
		!actor ||
		!reason ||
		capabilities === null ||
		displayCode === null ||
		!isDelegatedDisplayCode(displayCode) ||
		issuedAt === null ||
		expiresAt === null ||
		!endedAt.ok ||
		!revokedAt.ok ||
		caseReference === null ||
		!revokedByAdminId.ok ||
		!revokedByAdminDisplayName.ok ||
		!revokeReason.ok ||
		!isOneOf(value.status, DELEGATED_SESSION_STATUSES)
	) {
		return null;
	}
	return {
		sessionId: value.sessionId,
		displayCode,
		target,
		actor,
		reason,
		caseReference,
		capabilities,
		issuedAt,
		expiresAt,
		endedAt: endedAt.value,
		status: value.status,
		revokedAt: revokedAt.value,
		revokedByAdminId: revokedByAdminId.value,
		revokedByAdminDisplayName: revokedByAdminDisplayName.value,
		revokeReason: revokeReason.value,
	};
}

export function parseDelegatedOperationSessionPage(
	value: unknown,
): DelegatedOperationSessionPage | null {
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
		pageSize > DELEGATED_AUDIT_MAX_PAGE_SIZE
	) {
		return null;
	}
	const records: DelegatedOperationSessionRecord[] = [];
	for (const raw of value.records) {
		const record = parseDelegatedOperationSessionRecord(raw);
		if (!record) return null;
		records.push(record);
	}
	return { records, total, page, pageSize };
}

export function buildDelegatedSessionSearch(
	query: Partial<DelegatedSessionListQuery>,
): URLSearchParams {
	const search = new URLSearchParams();
	search.set("page", String(query.page && query.page > 0 ? query.page : 1));
	const pageSize =
		query.pageSize && query.pageSize > 0
			? Math.min(query.pageSize, DELEGATED_AUDIT_MAX_PAGE_SIZE)
			: 20;
	search.set("page_size", String(pageSize));
	if (isDelegatedNumericId(query.actorAdminId)) {
		search.set("actor_admin_id", query.actorAdminId);
	}
	if (isDelegatedNumericId(query.storeId)) {
		search.set("store_id", query.storeId);
	}
	if (isDelegatedDisplayCode(query.displayCode)) {
		search.set("display_code", query.displayCode);
	}
	if (query.dateFrom) search.set("date_from", query.dateFrom);
	if (query.dateTo) search.set("date_to", query.dateTo);
	return search;
}

export function buildDelegatedAllAuditLogSearch(
	query: Partial<DelegatedAllAuditLogQuery>,
): URLSearchParams {
	const search = buildDelegatedAuditLogSearch(query);
	if (query.actorAdminId) search.set("actor_admin_id", query.actorAdminId);
	if (query.storeId) search.set("store_id", query.storeId);
	return search;
}

export function delegatedAllAuditLogQueryKey(
	query: Partial<DelegatedAllAuditLogQuery>,
): readonly [string, string, string] {
	return [
		"delegated-governance",
		"all-audit-logs",
		buildDelegatedAllAuditLogSearch(query).toString(),
	] as const;
}

export function delegatedSessionListQueryKey(
	query: Partial<DelegatedSessionListQuery>,
): readonly [string, string, string] {
	return [
		"delegated-governance",
		"sessions",
		buildDelegatedSessionSearch(query).toString(),
	] as const;
}
