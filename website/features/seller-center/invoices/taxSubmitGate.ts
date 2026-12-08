import { SellerTaxObligation } from "@/lib/codemeta/enums";
import type { SellerTaxProfile } from "@/lib/invoices/seller-types";

export type TaxSubmitBlocker =
	| "not-editable"
	| "not-started"
	| "identity-incomplete"
	| "evidence-missing"
	| "cooldown";

export interface TaxSubmitGate {
	visible: boolean;

	blocker: TaxSubmitBlocker | null;
}

interface GateInput {
	profile: SellerTaxProfile | null;

	notStarted: boolean;

	editable: boolean;

	cooldownActive: boolean;
}

export function taxSubmitGate(input: GateInput): TaxSubmitGate {
	if (!input.editable) return { visible: false, blocker: "not-editable" };
	if (input.notStarted || input.profile === null) {
		return { visible: true, blocker: "not-started" };
	}
	if (input.cooldownActive) return { visible: true, blocker: "cooldown" };
	if (!isIdentityComplete(input.profile)) {
		return { visible: true, blocker: "identity-incomplete" };
	}
	if (input.profile.documents.length === 0) {
		return { visible: true, blocker: "evidence-missing" };
	}
	return { visible: true, blocker: null };
}

export function isIdentityComplete(profile: SellerTaxProfile): boolean {
	const id = profile.taxIdentity;
	const hasAddress =
		id.addressCity !== "" ||
		id.addressDistrict !== "" ||
		id.addressDetail !== "";
	if (
		id.entityType === "" ||
		id.legalName === "" ||
		id.responsibleName === "" ||
		!hasAddress
	) {
		return false;
	}
	if (id.claimedStatus === SellerTaxObligation.REQUIRED) return id.taxId !== "";
	return id.claimedStatus === SellerTaxObligation.EXEMPT;
}
