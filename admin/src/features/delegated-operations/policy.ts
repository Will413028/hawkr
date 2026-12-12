export const KNOWN_DELEGATED_OPERATION_CAPABILITIES = [
	"storefront.read",
	"storefront.write",
	"products.read",
	"products.write",
	"products.publish",
	"products.delete",
	"posts.read",
	"posts.write",
	"posts.publish",
	"orders.read",
	"media.upload",
] as const;

export type DelegatedOperationCapability =
	(typeof KNOWN_DELEGATED_OPERATION_CAPABILITIES)[number];

export const DELEGATED_OPERATION_PROHIBITED_AREAS = [
	"fulfillment",
	"shipment",
	"cancel",
	"refund",
	"payment",
	"finance",
	"identity",
	"certification",
	"account-security",
] as const;

const CAPABILITY_SET = new Set<string>(KNOWN_DELEGATED_OPERATION_CAPABILITIES);

const CAPABILITY_DEPENDENCIES: Partial<
	Record<DelegatedOperationCapability, DelegatedOperationCapability[]>
> = {
	"storefront.write": ["storefront.read"],
	"products.write": ["products.read"],
	"products.publish": ["products.read", "products.write"],
	"posts.write": ["posts.read"],
	"posts.publish": ["posts.read", "posts.write"],
	"products.delete": [],
	"media.upload": [],
};

export function hasAsciiControlCharacters(value: string): boolean {
	for (const character of value) {
		const code = character.charCodeAt(0);
		if (code <= 31 || code === 127) return true;
	}
	return false;
}

export function isDelegatedOperationCapability(
	value: unknown,
): value is DelegatedOperationCapability {
	return typeof value === "string" && CAPABILITY_SET.has(value);
}

export function parseDelegatedOperationCapabilities(
	value: unknown,
): DelegatedOperationCapability[] | null {
	if (!Array.isArray(value) || value.length === 0) return null;

	const granted = new Set<DelegatedOperationCapability>();
	const deduplicated: DelegatedOperationCapability[] = [];
	for (const candidate of value) {
		if (!isDelegatedOperationCapability(candidate) || granted.has(candidate)) {
			continue;
		}
		granted.add(candidate);
		deduplicated.push(candidate);
	}

	const parsed = deduplicated.filter((capability) =>
		(CAPABILITY_DEPENDENCIES[capability] ?? []).every((dependency) =>
			granted.has(dependency),
		),
	);
	return parsed.length > 0 ? parsed : null;
}

export function isSafeOpaqueId(value: unknown): value is string {
	return (
		typeof value === "string" &&
		value.length > 0 &&
		value.length <= 128 &&
		value === value.trim() &&
		!hasAsciiControlCharacters(value) &&
		!value.includes("/") &&
		!value.includes("\\")
	);
}

export function isSafeReference(value: unknown): value is string {
	return (
		typeof value === "string" &&
		value.length > 0 &&
		value.length <= 200 &&
		value === value.trim() &&
		!hasAsciiControlCharacters(value)
	);
}
