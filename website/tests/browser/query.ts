import { expect } from "vitest";

export function queryRequired<T extends Element>(
	root: ParentNode,
	selector: string,
): T {
	const element = root.querySelector<T>(selector);
	expect(element, `找不到 ${selector}`).not.toBeNull();
	return element as T;
}
