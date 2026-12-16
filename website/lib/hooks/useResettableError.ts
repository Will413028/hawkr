"use client";

import * as React from "react";
import { useBFCacheReset } from "./useBFCacheReset";

export function useResettableError(
	resetKey?: unknown,
): [string | null, React.Dispatch<React.SetStateAction<string | null>>] {
	const [error, setError] = React.useState<string | null>(null);
	useBFCacheReset(() => setError(null));
	// biome-ignore lint/correctness/useExhaustiveDependencies: resetKey is the only intended trigger; setError is stable
	React.useEffect(() => {
		setError(null);
	}, [resetKey]);
	return [error, setError];
}
