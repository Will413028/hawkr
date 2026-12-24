import {
	type Timestamp,
	timestampDate,
	timestampFromDate,
} from "@bufbuild/protobuf/wkt";
import {
	AuthorizationSource,
	type CapabilityDescriptor,
} from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";

export const DELEGATION_SOURCE_REFERENCE_MIN_LENGTH = 4;
export const DELEGATION_SOURCE_REFERENCE_MAX_LENGTH = 200;

export const DELEGATION_REASON_MAX_LENGTH = 200;

export const READ_CAPABILITIES: ReadonlySet<Capability> = new Set([
	Capability.STOREFRONT_READ,
	Capability.PRODUCTS_READ,
	Capability.POSTS_READ,
	Capability.ORDERS_READ,
]);

export function needsSellerConsent(
	source: AuthorizationSource | 0,
	capability: Capability,
): boolean {
	return (
		source === AuthorizationSource.PLATFORM_POLICY &&
		capability === Capability.ORDERS_REFUND
	);
}

export interface DelegationCapabilityCatalog {
	capabilities: readonly CapabilityDescriptor[];
}

function directDependencies(
	catalog: DelegationCapabilityCatalog,
): Map<Capability, readonly Capability[]> {
	return new Map(
		catalog.capabilities.map((descriptor) => [
			descriptor.capability,
			descriptor.dependsOn,
		]),
	);
}

function orderByCatalog(
	catalog: DelegationCapabilityCatalog,
	values: Iterable<Capability>,
): Capability[] {
	const wanted = new Set(values);
	const ordered = catalog.capabilities
		.map((descriptor) => descriptor.capability)
		.filter((value) => wanted.has(value));
	const extras = [...wanted]
		.filter((value) => !ordered.includes(value))
		.sort((a, b) => a - b);
	return [...ordered, ...extras];
}

export function delegationCapabilityDependencyClosure(
	catalog: DelegationCapabilityCatalog,
	value: Capability,
): Capability[] {
	const deps = directDependencies(catalog);
	const visited = new Set<Capability>();
	const stack = [...(deps.get(value) ?? [])];
	while (stack.length > 0) {
		const current = stack.pop() as Capability;
		if (current === value || visited.has(current)) continue;
		visited.add(current);
		stack.push(...(deps.get(current) ?? []));
	}
	return orderByCatalog(catalog, visited);
}

export function selectDelegationCapability(
	catalog: DelegationCapabilityCatalog,
	selected: readonly Capability[],
	value: Capability,
): Capability[] {
	return orderByCatalog(catalog, [
		...selected,
		value,
		...delegationCapabilityDependencyClosure(catalog, value),
	]);
}

export function deselectDelegationCapability(
	catalog: DelegationCapabilityCatalog,
	selected: readonly Capability[],
	value: Capability,
): Capability[] {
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
	selected: readonly Capability[],
): Map<Capability, Capability[]> {
	const chosen = orderByCatalog(catalog, selected);
	const required = new Map<Capability, Capability[]>();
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
	selected: readonly Capability[],
): Capability[] {
	const chosen = new Set(selected);
	const missing = new Set<Capability>();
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
	selected: readonly Capability[],
): Capability[] {
	const known = new Set(catalog.capabilities.map((d) => d.capability));
	return [...new Set(selected)]
		.filter((value) => !known.has(value))
		.sort((a, b) => a - b);
}

export function toDelegationEffectiveUntil(local: string): Timestamp | null {
	if (!local.trim()) return null;
	const parsed = new Date(local);
	if (Number.isNaN(parsed.getTime())) return null;
	return timestampFromDate(parsed);
}

export function toDelegationLocalDateTime(ts: Timestamp | undefined): string {
	if (!ts) return "";
	const parsed = timestampDate(ts);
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
