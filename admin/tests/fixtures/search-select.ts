import assert from "node:assert/strict";
import { byId, dom, maybeById, React, setValue, until } from "./dom-harness";

export const optionsOf = (id: string) => [
	...dom.window.document.querySelectorAll<HTMLButtonElement>(
		`#${id}-results .search-select__option`,
	),
];

export const selectedText = (id: string) =>
	maybeById(`${id}-selected`)?.textContent ?? "";

export async function pressEnter(id: string) {
	await React.act(async () => {
		byId(id).dispatchEvent(
			new dom.window.KeyboardEvent("keydown", { key: "Enter", bubbles: true }),
		);
	});
}

export async function searchFor(id: string, keyword: string) {
	await React.act(async () => {
		setValue(byId(id), keyword);
	});
	await pressEnter(id);
	await until(
		() =>
			maybeById(`${id}-results`) !== null &&
			!byId(`${id}-results`).textContent?.includes("搜尋中…"),
		`${id} 的搜尋結果`,
	);
}

export async function pickOption(id: string, text: string) {
	const option = optionsOf(id).find(
		(o) => o.textContent?.includes(text) || o.dataset.choiceId === text,
	);
	assert.ok(option, `${id} 沒有含「${text}」的選項`);
	await React.act(async () => {
		option.click();
	});
	await until(() => maybeById(`${id}-results`) === null, `${id} 選定`);
}

export async function searchAndPick(
	id: string,
	keyword: string,
	text = keyword,
) {
	await searchFor(id, keyword);
	await pickOption(id, text);
}
