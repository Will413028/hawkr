export type Flavor = "dev" | "prod";

const FALLBACK: Flavor = "dev";

function readFlavor(): Flavor {
	const raw = process.env.NEXT_PUBLIC_FLAVOR?.trim().toLowerCase();
	if (raw === "dev" || raw === "prod") return raw;
	return FALLBACK;
}

let _cached: Flavor | null = null;

export function currentFlavor(): Flavor {
	if (_cached !== null) return _cached;
	_cached = readFlavor();
	return _cached;
}

export const isDevFlavor = () => currentFlavor() === "dev";

export function __setFlavorForTest(flavor: Flavor | null) {
	_cached = flavor;
}
