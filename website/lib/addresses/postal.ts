export interface TwAddressParts {
	administrativeArea: string;
	locality: string;
	addressLine: string;
}

export function twPostalAddress(parts: TwAddressParts) {
	const line = parts.addressLine.trim();
	return {
		regionCode: "TW",
		administrativeArea: parts.administrativeArea,
		locality: parts.locality,
		addressLines: line === "" ? [] : [line],
	};
}

export function addressLineOf(
	address: { addressLines: readonly string[] } | undefined,
): string {
	return address?.addressLines.join(" ") ?? "";
}
