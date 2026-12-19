export function buyerCurrencySymbol(currencyCode: string): string {
	if (!currencyCode) return "";
	try {
		const parts = new Intl.NumberFormat("en", {
			style: "currency",
			currency: currencyCode,
		}).formatToParts(0);
		return (
			parts.find((part) => part.type === "currency")?.value ?? currencyCode
		);
	} catch {
		return currencyCode;
	}
}

export function buyerCurrencyName(
	currencyCode: string,
	locale = "zh-TW",
): string {
	if (!currencyCode) return "";
	try {
		return (
			new Intl.DisplayNames(locale, { type: "currency" }).of(currencyCode) ??
			currencyCode
		);
	} catch {
		return currencyCode;
	}
}

export function formatBuyerAmount(value: string, currencyCode: string): string {
	const [integer, fraction] = value.split(".");
	const grouped = new Intl.NumberFormat("zh-TW").format(BigInt(integer));
	return `${buyerCurrencySymbol(currencyCode)}${grouped}${fraction ? `.${fraction}` : ""}`;
}
