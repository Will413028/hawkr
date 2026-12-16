import JsonLd from "@/components/seo/JsonLd";
import FaqPage from "@/features/content/faq/FaqPage";
import { faqCategories } from "@/lib/content/data";
import { faqSchema } from "@/lib/seo/jsonld";
import { localeFromParam, pageMetadata } from "@/lib/seo/metadata";
import en from "@/messages/en.json";
import zhTW from "@/messages/zh-TW.json";

export async function generateMetadata(props: {
	params: Promise<{ locale: string }>;
}) {
	const locale = localeFromParam((await props.params).locale);
	return pageMetadata({
		title: "常見問題",
		description: MESSAGES[locale].content.faqMetaDescription,
		path: "/faq",
	})(props);
}

const MESSAGES = { "zh-TW": zhTW, en } as const;

const faqItems = faqCategories.flatMap((cat) =>
	cat.items.map((it) => ({ q: it.q, a: it.a })),
);

export default async function Page({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const locale = localeFromParam((await params).locale);
	return (
		<>
			<JsonLd data={faqSchema(faqItems, locale)} />
			<FaqPage />
		</>
	);
}
