import { useEffect, useState } from "react";

export function useRevealed<T>() {
	const [revealed, setRevealed] = useState<T | null>(null);
	useEffect(() => {
		const mask = () => setRevealed(null);
		window.addEventListener("pagehide", mask);
		return () => window.removeEventListener("pagehide", mask);
	}, []);
	return [revealed, setRevealed] as const;
}
