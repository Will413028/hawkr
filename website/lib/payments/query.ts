type SearchParamsLike = {
	get(name: string): string | null;
};

export function readPaymentOrderNo(params: SearchParamsLike | null) {
	return params?.get("order")?.trim() ?? "";
}
