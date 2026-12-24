import { countyByCode, formatAddress, townByCode } from "./lookup";

export const DEFAULT_REGION_CODE = "TW";

const DATASET_REGION_CODE = "TW";

export interface PostalAddressParts {
	regionCode: string;
	administrativeArea?: string;
	locality?: string;
	postalCode?: string;
	addressLines?: readonly string[];
}

export function hasRegionDataset(regionCode: string): boolean {
	return regionCode === DATASET_REGION_CODE;
}

export function findAdministrativeArea(
	regionCode: string,
	code: string,
): { name: string } | undefined {
	return hasRegionDataset(regionCode) ? countyByCode(code) : undefined;
}

export function findLocality(
	regionCode: string,
	code: string,
): { name: string; administrativeArea: string } | undefined {
	const town = hasRegionDataset(regionCode) ? townByCode(code) : undefined;
	return town
		? { name: town.name, administrativeArea: town.countyCode }
		: undefined;
}

export function areaNames(address: PostalAddressParts): {
	administrativeArea: string;
	locality: string;
} {
	const administrativeArea = address.administrativeArea ?? "";
	const locality = address.locality ?? "";
	if (!hasRegionDataset(address.regionCode)) {
		return { administrativeArea, locality };
	}
	const town = townByCode(locality);
	if (town) {
		return { administrativeArea: town.countyName, locality: town.name };
	}
	return {
		administrativeArea: countyByCode(administrativeArea)?.name ?? "",
		locality: "",
	};
}

export function regionName(regionCode: string, locale: string): string {
	if (!regionCode) return "";
	const names = new Intl.DisplayNames([locale], { type: "region" });
	try {
		return names.of(regionCode) ?? regionCode;
	} catch (error) {
		if (error instanceof RangeError) return regionCode;
		throw error;
	}
}

export function formatPostalAddress(
	address: PostalAddressParts,
	locale: string,
): string {
	const lines = address.addressLines ?? [];
	if (hasRegionDataset(address.regionCode)) {
		return formatAddress(address.locality ?? "", lines.join(" "));
	}
	return [
		...lines,
		address.locality,
		address.administrativeArea,
		address.postalCode,
		regionName(address.regionCode, locale),
	]
		.filter(Boolean)
		.join(", ");
}

export function formatArea(
	address: PostalAddressParts,
	locale: string,
): string {
	if (hasRegionDataset(address.regionCode)) {
		const names = areaNames(address);
		return `${names.administrativeArea}${names.locality}`;
	}
	return formatPostalAddress(
		{
			regionCode: address.regionCode,
			administrativeArea: address.administrativeArea,
			locality: address.locality,
		},
		locale,
	);
}
