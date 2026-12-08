import type { RoleSlot } from "@/lib/auth/active-role";
import type { MyStore } from "@/lib/seller/store";

export type SellerChatDecision =
	| "open"
	| "switch_role"
	| "own_store"
	| "checking_identity"
	| "identity_unavailable";

interface SellerChatDecisionInput {
	activeRole: RoleSlot | null;
	hasSellerRole: boolean;
	sellerProfileMissing: boolean;
	sellerSelf: MyStore | null;
	sellerSelfLoading: boolean;
	targetSellerId: string;
}

function normalizedSellerId(value: unknown): string {
	return String(value ?? "").trim();
}

export function resolveSellerChatTargetId(seller: {
	storeId?: string | null;
}): string | null {
	return normalizedSellerId(seller.storeId) || null;
}

export function isOwnSellerTarget(
	targetSellerId: string,
	sellerSelf: MyStore | null,
): boolean {
	const target = normalizedSellerId(targetSellerId);
	if (!target || !sellerSelf) return false;

	return [sellerSelf.store?.id, sellerSelf.store?.storeCode]
		.map(normalizedSellerId)
		.some((selfId) => selfId !== "" && selfId === target);
}

export function decideSellerChatAction({
	activeRole,
	hasSellerRole,
	sellerProfileMissing,
	sellerSelf,
	sellerSelfLoading,
	targetSellerId,
}: SellerChatDecisionInput): SellerChatDecision {
	if (activeRole !== "buyer") return "switch_role";
	if (!hasSellerRole) return "open";

	if (sellerSelf) {
		return isOwnSellerTarget(targetSellerId, sellerSelf) ? "own_store" : "open";
	}

	if (sellerProfileMissing) return "open";
	if (sellerSelfLoading) return "checking_identity";
	return "identity_unavailable";
}
