export interface KnownBuyer {
	name: string;
	deleted: boolean;
}

export function buyerLabel(
	t: (key: "buyerNameUnavailable" | "buyerDeleted" | "buyerUnnamed") => string,
	buyer: KnownBuyer | undefined,
): string {
	if (!buyer) return t("buyerNameUnavailable");
	if (buyer.deleted) return t("buyerDeleted");
	return buyer.name || t("buyerUnnamed");
}
