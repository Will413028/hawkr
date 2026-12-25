import { hasRegionDataset } from "@hawkr/twaddr/postal-address";

export interface PostalParts {
	regionCode: string;
	administrativeArea: string;
	locality: string;
	postalCode?: string;
	addressLine: string;
}

export function postalAddressOf(parts: PostalParts) {
	const line = parts.addressLine.trim();
	return {
		regionCode: parts.regionCode,
		administrativeArea: parts.administrativeArea,
		locality: parts.locality,
		...(parts.postalCode && !hasRegionDataset(parts.regionCode)
			? { postalCode: parts.postalCode }
			: {}),
		addressLines: line === "" ? [] : [line],
	};
}

export function addressLineOf(
	address: { addressLines: readonly string[] } | undefined,
): string {
	return address?.addressLines.join(" ") ?? "";
}
