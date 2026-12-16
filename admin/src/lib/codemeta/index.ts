export * from "./generated";

export type CodeLabelMap = Record<string, string>;

export function codeLabel(
	map: CodeLabelMap,
	value: string | number | null | undefined,
): string {
	if (value === null || value === undefined || value === "") return "—";
	const key = String(value);
	return map[key] ?? key;
}

export function toOptions(
	map: CodeLabelMap,
	order?: readonly string[],
): Array<[string, string]> {
	if (!order) return Object.entries(map);
	const listed = order.filter((k) => k in map);
	const rest = Object.keys(map).filter((k) => !listed.includes(k));
	return [...listed, ...rest].map((k) => [k, map[k]] as [string, string]);
}
