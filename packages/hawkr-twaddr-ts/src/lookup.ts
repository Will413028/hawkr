import { COUNTIES as COUNTY_ROWS, TOWNS as TOWN_ROWS } from "./twaddr.gen";

export interface County {
	code: string;
	name: string;
}

export interface Town {
	code: string;
	name: string;
	countyCode: string;
	countyName: string;
	postalCode: string;
}

export const COUNTIES: readonly County[] = COUNTY_ROWS;

const COUNTIES_BY_CODE: ReadonlyMap<string, County> = new Map(
	COUNTIES.map((c) => [c.code, c]),
);

export const TOWNS: readonly Town[] = TOWN_ROWS.map((t) => ({
	...t,
	countyName: COUNTIES_BY_CODE.get(t.countyCode)?.name ?? "",
}));

const TOWNS_BY_CODE: ReadonlyMap<string, Town> = new Map(
	TOWNS.map((t) => [t.code, t]),
);

const TOWNS_BY_COUNTY: ReadonlyMap<string, readonly Town[]> = (() => {
	const map = new Map<string, Town[]>();
	for (const town of TOWNS) {
		const list = map.get(town.countyCode);
		if (list) list.push(town);
		else map.set(town.countyCode, [town]);
	}
	return map;
})();

export function townByCode(code: string): Town | undefined {
	return TOWNS_BY_CODE.get(code);
}

export function countyByCode(code: string): County | undefined {
	return COUNTIES_BY_CODE.get(code);
}

export function townsByCounty(countyCode: string): readonly Town[] {
	return TOWNS_BY_COUNTY.get(countyCode) ?? [];
}

export function countyCodeOfTownCode(code: string): string {
	return code.slice(0, 5);
}

export function postalCodeByTownCode(code: string): string {
	return TOWNS_BY_CODE.get(code)?.postalCode ?? "";
}

function toMoiSpelling(name: string): string {
	return name.trim().replaceAll("台", "臺");
}

const TOWNS_BY_NAME: ReadonlyMap<string, Town> = new Map(
	TOWNS.map((t) => [`${t.countyName}\u0000${t.name}`, t]),
);

export function townByName(countyName: string, townName: string): Town | null {
	return (
		TOWNS_BY_NAME.get(
			`${toMoiSpelling(countyName)}\u0000${toMoiSpelling(townName)}`,
		) ?? null
	);
}

export function formatAddress(townCode: string, detail: string): string {
	const town = TOWNS_BY_CODE.get(townCode);
	if (!town) return detail;
	return `${town.countyName}${town.name}${detail}`;
}
