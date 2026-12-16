import { expect, vi } from "vitest";

export function waitFor<T>(
	callback: () => T | Promise<T>,
	options: { timeout?: number } = {},
) {
	return vi.waitFor(callback, { timeout: 5000, interval: 50, ...options });
}

export async function expectTextContains(
	getElement: () => Element | null,
	text: string,
) {
	if (text === "") throw new TypeError("expectTextContains 不接受空字串");
	await waitFor(() => {
		const element = getElement();
		expect(element, "找不到元素").not.toBeNull();
		const actual = (element?.textContent ?? "").replace(/\s+/g, " ").trim();
		expect(actual).toContain(text);
	});
}

export async function expectAbsent(query: () => Element | null) {
	await waitFor(() => expect(query()).toBeNull());
}

export function required<T>(value: T | null | undefined, what: string): T {
	expect(value, `找不到 ${what}`).not.toBeNull();
	expect(value, `找不到 ${what}`).not.toBeUndefined();
	return value as T;
}
