import {
	AuditAction,
	AuditResourceType,
	AuditResult,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { hasAsciiControlCharacters } from "./policy";

export function isDelegatedNumericId(value: unknown): value is string {
	return typeof value === "string" && /^\d{1,19}$/u.test(value);
}

const UUID_PATTERN =
	/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/iu;

export function isDelegatedSessionId(value: unknown): value is string {
	return typeof value === "string" && UUID_PATTERN.test(value);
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

function enumMembers<E extends number>(
	source: Record<string, string | E>,
): E[] {
	return Object.values(source)
		.filter((value): value is E => typeof value === "number" && value !== 0)
		.sort((a, b) => a - b);
}

export const DELEGATED_AUDIT_RESULTS = enumMembers<AuditResult>(AuditResult);

export const DELEGATED_AUDIT_RESOURCE_TYPES =
	enumMembers<AuditResourceType>(AuditResourceType);

export const DELEGATED_AUDIT_ACTIONS = enumMembers<AuditAction>(AuditAction);

export interface DelegatedAuditActionGroup {
	resourceType: AuditResourceType;
	actions: AuditAction[];
}

type AssertNever<T extends never> = T;

export type UngroupedAuditActionName = AssertNever<
	Exclude<
		keyof typeof AuditAction,
		"UNSPECIFIED" | `${keyof typeof AuditResourceType}_${string}`
	>
>;

export function delegatedAuditActionGroups(): DelegatedAuditActionGroup[] {
	return DELEGATED_AUDIT_RESOURCE_TYPES.map((resourceType) => ({
		resourceType,
		actions: DELEGATED_AUDIT_ACTIONS.filter((action) =>
			AuditAction[action].startsWith(`${AuditResourceType[resourceType]}_`),
		),
	})).filter((group) => group.actions.length > 0);
}

export function enumClass(
	source: Record<number, string>,
	value: number,
): string {
	return (source[value] ?? "unspecified").toLowerCase();
}
