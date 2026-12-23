export function floatingContainerFor(anchor: Element | null): HTMLElement {
	return (
		anchor?.closest<HTMLElement>("[data-hk-overlay-root]") ?? document.body
	);
}
