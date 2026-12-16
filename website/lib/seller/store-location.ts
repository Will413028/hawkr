import { townByCode } from "@hawkr/twaddr/lookup";

export interface StoreLocation {
	city: string;
	district: string;
}

export function storeLocation(area: {
	regionCode: string;
	locality: string;
}): StoreLocation | undefined {
	if (area.regionCode !== "TW") return undefined;
	const town = townByCode(area.locality);
	return town ? { city: town.countyName, district: town.name } : undefined;
}
