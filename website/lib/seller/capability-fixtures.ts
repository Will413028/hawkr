import { create } from "@bufbuild/protobuf";
import {
	type CapabilityStatus,
	CapabilityStatusSchema,
	SellerCapability,
	type SellerRequirement,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";

export function activeStatuses(
	capabilities: readonly SellerCapability[],
): CapabilityStatus[] {
	return capabilities.map((capability) =>
		create(CapabilityStatusSchema, { capability, active: true }),
	);
}

export function publicListingStatus(
	missing: readonly SellerRequirement[],
): CapabilityStatus {
	return create(CapabilityStatusSchema, {
		capability: SellerCapability.PUBLIC_LISTING,
		active: missing.length === 0,
		missing: [...missing],
	});
}

export function capabilityStatuses(
	granted: readonly SellerCapability[],
	missing: readonly SellerRequirement[],
): CapabilityStatus[] {
	const all = Object.values(SellerCapability).filter(
		(v): v is SellerCapability =>
			typeof v === "number" &&
			v !== SellerCapability.UNSPECIFIED &&
			v !== SellerCapability.PUBLIC_LISTING,
	);
	return all.map((capability) => {
		const active = granted.includes(capability);
		return create(CapabilityStatusSchema, {
			capability,
			active,
			missing: active ? [] : [...missing],
		});
	});
}
