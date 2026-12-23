import type { AppLocale } from "@/lib/intl/locales";
import enJson from "./en.json";
import {
	contactSubjectIds,
	faqStructure,
	guideStructure,
	helpFaqRefs,
	type ruleIds,
} from "./structure";
import zhJson from "./zh-TW.json";

type RuleId = (typeof ruleIds)[number];
type FaqCategoryShape = (typeof faqStructure)[number];
type GuideChapterShape = (typeof guideStructure)[number];

type Keyed<S> = S extends readonly string[] ? Record<S[number], string> : never;

type FaqItemText<I> = { q: string; a: string } & (I extends {
	steps: infer S;
}
	? { steps: Keyed<S> }
	: unknown) &
	(I extends { note: true } ? { note: string } : unknown);

type GuideItemText<I> = { title: string } & (I extends { summary: true }
	? { summary: string }
	: unknown) &
	(I extends { steps: infer S } ? { steps: Keyed<S> } : unknown) &
	(I extends { notes: infer N } ? { notes: Keyed<N> } : unknown);

type FaqCategoriesText = {
	[C in FaqCategoryShape as C["id"]]: {
		name: string;
		items: {
			[I in C["items"][number] as I["id"]]: FaqItemText<I>;
		};
	};
};

type GuideChaptersText = {
	[C in GuideChapterShape as C["id"]]: {
		items: {
			[I in C["items"][number] as I["id"]]: GuideItemText<I>;
		};
	} & (C extends { named: true } ? { name: string } : unknown);
};

type StructuredText = {
	rules: Record<RuleId, string>;
	faq: { categories: FaqCategoriesText };
	guide: { chapters: GuideChaptersText };
	contact: {
		subjects: Record<(typeof contactSubjectIds)[number], string>;
	};
};

export type HelpText = typeof zhJson & StructuredText;

const zhText: HelpText & typeof enJson = zhJson;
const enText: HelpText = enJson;

export const helpText: Record<AppLocale, HelpText> = {
	"zh-TW": zhText,
	en: enText,
};

const SENTENCE_GAP: Record<AppLocale, string> = { "zh-TW": "", en: " " };

type LooseFaqCategory = {
	name: string;
	items: Record<
		string,
		{ q: string; a: string; note?: string; steps?: Record<string, string> }
	>;
};

type LooseGuideChapter = {
	name?: string;
	items: Record<
		string,
		{
			title: string;
			summary?: string;
			steps?: Record<string, string>;
			notes?: Record<string, string>;
		}
	>;
};

type FaqItemShape = {
	id: string;
	steps?: readonly string[];
	note?: boolean;
	rules?: readonly RuleId[];
};

type GuideItemShape = {
	id: string;
	no?: string;
	path?: string;
	steps?: readonly string[];
	notes?: readonly string[];
	rules?: readonly RuleId[];
};

export function faqCategoriesFor(locale: AppLocale) {
	const text = helpText[locale];
	const categories: Record<string, LooseFaqCategory> = text.faq.categories;
	return faqStructure.map((category) => {
		const categoryText = categories[category.id];
		const items: readonly FaqItemShape[] = category.items;
		return {
			id: category.id,
			icon: category.icon,
			audience: category.audience,
			name: categoryText.name,
			items: items.map((item) => {
				const itemText = categoryText.items[item.id];
				return {
					id: item.id,
					q: itemText.q,
					a: [
						itemText.a,
						...(item.rules ?? []).map((rule) => text.rules[rule]),
					].join(SENTENCE_GAP[locale]),
					note: item.note ? itemText.note : undefined,
					steps: item.steps?.map((step) => itemText.steps?.[step] ?? ""),
				};
			}),
		};
	});
}

export type FaqCategoryView = ReturnType<typeof faqCategoriesFor>[number];

export function guideChaptersFor(locale: AppLocale) {
	const text = helpText[locale];
	const chapters: Record<string, LooseGuideChapter> = text.guide.chapters;
	return guideStructure.map((chapter) => {
		const chapterText = chapters[chapter.id];
		const items: readonly GuideItemShape[] = chapter.items;
		return {
			id: chapter.id,
			icon: chapter.icon,
			name: chapterText.name,
			items: items.map((item) => {
				const itemText = chapterText.items[item.id];
				const notes = [
					...(item.notes?.map((note) => itemText.notes?.[note] ?? "") ?? []),
					...(item.rules ?? []).map((rule) => text.rules[rule]),
				];
				return {
					id: item.id,
					no: item.no ?? chapterText.name,
					path: item.path,
					title: itemText.title,
					summary: itemText.summary,
					steps: item.steps?.map((step) => itemText.steps?.[step] ?? ""),
					notes: notes.length > 0 ? notes : undefined,
				};
			}),
		};
	});
}

export type GuideChapterView = ReturnType<typeof guideChaptersFor>[number];

export function contactSubjectsFor(locale: AppLocale) {
	return contactSubjectIds.map((id) => ({
		value: helpText["zh-TW"].contact.subjects[id],
		label: helpText[locale].contact.subjects[id],
	}));
}

export function helpFaqFor(locale: AppLocale) {
	const categories = faqCategoriesFor(locale);
	return helpFaqRefs.flatMap((ref) =>
		categories
			.filter((category) => category.id === ref.category)
			.flatMap((category) =>
				category.items.filter((item) => item.id === ref.item),
			),
	);
}

export type CardLabels = HelpText["common"];
export type FaqPageText = HelpText["faq"]["page"];
export type GuidePageText = HelpText["guide"]["page"];
export type ContactPageText = HelpText["contact"]["page"];
export type ContactSubject = ReturnType<typeof contactSubjectsFor>[number];
