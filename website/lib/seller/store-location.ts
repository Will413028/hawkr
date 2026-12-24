import { areaNames, hasRegionDataset } from "@hawkr/twaddr/postal-address";

export interface StoreLocation {
	city: string;
	district: string;
}

export function storeLocation(area: {
	regionCode: string;
	locality: string;
}): StoreLocation | undefined {
	if (!hasRegionDataset(area.regionCode)) return undefined;
	const names = areaNames(area);
	return names.locality
		? { city: names.administrativeArea, district: names.locality }
		: undefined;
}
