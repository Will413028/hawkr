import { townByCode } from "@hawkr/twaddr/lookup";

export interface StoreLocation {
	city: string;
	district: string;
}

export function storeLocation(townCode: string): StoreLocation | undefined {
	const town = townByCode(townCode);
	return town ? { city: town.countyName, district: town.name } : undefined;
}
