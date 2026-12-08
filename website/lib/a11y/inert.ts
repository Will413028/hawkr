function isolationRoots(): HTMLElement[] {
	return Array.from(document.querySelectorAll<HTMLElement>(".page-wrapper"));
}

export function setInertOutside(exclude?: HTMLElement | null): () => void {
	if (typeof document === "undefined") return () => {};

	const previous: Array<[HTMLElement, boolean]> = [];
	for (const root of isolationRoots()) {
		if (exclude && root.contains(exclude)) continue;
		previous.push([root, root.inert]);
		root.inert = true;
	}

	let released = false;
	return () => {
		if (released) return;
		released = true;
		for (const [root, state] of previous) {
			root.inert = state;
		}
	};
}
