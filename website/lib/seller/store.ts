import { Code, ConnectError } from "@connectrpc/connect";
import {
	type CapabilityStatus,
	type GetMyStoreResponse,
	SellerCapability,
	SellerRequirement,
	type Store,
	StoreStatus,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { imageUri } from "../media/image";

export type MyStore = GetMyStoreResponse;

export function isStoreMissing(error: unknown): boolean {
	return error != null && ConnectError.from(error).code === Code.NotFound;
}

export function storeIdOf(my: MyStore | null | undefined): string | undefined {
	return my?.store?.id || undefined;
}

export function capabilityStatus(
	my: MyStore | null | undefined,
	capability: SellerCapability,
): CapabilityStatus | undefined {
	return my?.capabilities.find((status) => status.capability === capability);
}

export function activeCapabilities(
	my: MyStore | null | undefined,
): readonly SellerCapability[] {
	return (my?.capabilities ?? [])
		.filter(
			(status) =>
				status.active && status.capability !== SellerCapability.UNSPECIFIED,
		)
		.map((status) => status.capability);
}

export function missingOf(
	my: MyStore | null | undefined,
	capability: SellerCapability,
): readonly SellerRequirement[] | undefined {
	return capabilityStatus(my, capability)?.missing;
}

export function missingRequirements(
	my: MyStore | null | undefined,
): readonly SellerRequirement[] | undefined {
	return missingOf(my, SellerCapability.PUBLIC_LISTING);
}

export const STORE_STATE_UNKNOWN_MESSAGE =
	"目前無法確認商店狀態，請重新整理後再試一次";

export function isStoreCertified(my: MyStore | null | undefined): boolean {
	const missing = missingRequirements(my);
	return (
		missing !== undefined &&
		!missing.includes(SellerRequirement.ONBOARDING_COMPLETE)
	);
}

export function isStoreSuspended(my: MyStore | null | undefined): boolean {
	return my?.suspended === true;
}

export function isStoreClosing(my: MyStore | null | undefined): boolean {
	return my?.store?.status === StoreStatus.CLOSING;
}

export function isStoreClosed(my: MyStore | null | undefined): boolean {
	return my?.store?.status === StoreStatus.CLOSED;
}

export function isClosedWithUnsettledPayouts(
	my: MyStore | null | undefined,
): boolean {
	return isStoreClosed(my) && my?.closing?.hasUnsettledPayouts === true;
}

export function needsOnboarding(my: MyStore | null | undefined): boolean {
	return !my?.store?.onboardingCompleted;
}

export function hasCapability(
	my: MyStore | null | undefined,
	capability: SellerCapability,
): boolean {
	return (
		capability !== SellerCapability.UNSPECIFIED &&
		(capabilityStatus(my, capability)?.active ?? false)
	);
}

export function storeImageUrls(store: Store | undefined): {
	logoUrl: string | undefined;
	coverUrl: string | undefined;
} {
	return {
		logoUrl: imageUri(store?.logo, "avatar"),
		coverUrl: imageUri(store?.coverImage, "banner"),
	};
}
