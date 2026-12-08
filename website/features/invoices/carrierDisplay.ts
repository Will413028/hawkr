export type CarrierRowKind = "carrier" | "recipientTaxId" | "none";

export function carrierRowKindOf(
	carrierSummary: string,
	carrierType: string,
): CarrierRowKind {
	if (carrierType && carrierSummary) return "carrier";
	if (carrierSummary) return "recipientTaxId";
	return "none";
}
