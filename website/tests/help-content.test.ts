import assert from "node:assert/strict";
import { test } from "node:test";
import { helpFaqFor, helpText } from "../lib/content/help";
import {
	contactSubjectIds,
	faqStructure,
	guideStructure,
	helpFaqRefs,
	ruleIds,
} from "../lib/content/help/structure";

function leafKeys(value: unknown, prefix = ""): string[] {
	if (typeof value !== "object" || value === null) return [prefix];
	return Object.entries(value)
		.flatMap(([key, child]) => leafKeys(child, `${prefix}.${key}`))
		.sort();
}

test("both languages carry exactly the same keys", () => {
	assert.deepEqual(leafKeys(helpText.en), leafKeys(helpText["zh-TW"]));
});

test("no text is left empty", () => {
	for (const text of Object.values(helpText)) {
		const walk = (value: unknown, path: string) => {
			if (typeof value === "string") {
				assert.ok(value.trim().length > 0, path);
				return;
			}
			for (const [key, child] of Object.entries(value as object)) {
				walk(child, `${path}.${key}`);
			}
		};
		walk(text, "help");
	}
});

test("English text has no Han characters", () => {
	assert.doesNotMatch(JSON.stringify(helpText.en), /\p{Script=Han}/u);
});

test("the text files hold nothing the structure does not use", () => {
	const text = helpText["zh-TW"];
	const ids = (entries: readonly { id: string }[]) =>
		entries.map((entry) => entry.id).sort();
	assert.deepEqual(Object.keys(text.faq.categories).sort(), ids(faqStructure));
	assert.deepEqual(
		Object.keys(text.guide.chapters).sort(),
		ids(guideStructure),
	);
	for (const category of faqStructure) {
		assert.deepEqual(
			Object.keys(text.faq.categories[category.id].items).sort(),
			ids(category.items),
		);
	}
	for (const chapter of guideStructure) {
		assert.deepEqual(
			Object.keys(text.guide.chapters[chapter.id].items).sort(),
			ids(chapter.items),
		);
	}
	assert.deepEqual(Object.keys(text.rules).sort(), [...ruleIds].sort());
	assert.deepEqual(
		Object.keys(text.contact.subjects).sort(),
		[...contactSubjectIds].sort(),
	);
});

test("every help-centre question comes from the FAQ", () => {
	for (const locale of ["zh-TW", "en"] as const) {
		assert.equal(helpFaqFor(locale).length, helpFaqRefs.length);
	}
});
