export interface DelegatedProductTotals {
	all: number;
	active: number;
	off: number;
	draft: number;
}

export interface DelegatedProductKpi {
	total: number | null;
	active: number | null;
	off: number | null;

	lowStock: number | null;
	draft: number | null;
}

export function delegatedProductKpi(
	totals: DelegatedProductTotals | null,
): DelegatedProductKpi {
	return {
		total: totals?.all ?? null,
		active: totals?.active ?? null,
		off: totals?.off ?? null,
		lowStock: null,
		draft: totals?.draft ?? null,
	};
}
