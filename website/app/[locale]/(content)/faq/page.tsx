import JsonLd from "@/components/seo/JsonLd";
import FaqPage from "@/features/content/faq/FaqPage";
import { faqCategoriesFor, helpText } from "@/lib/content/help";
import { faqSchema } from "@/lib/seo/jsonld";
import { localeFromParam, pageMetadata } from "@/lib/seo/metadata";

type Props = { params: Promise<{ locale: string }> };

export async function generateMetadata(props: Props) {
	const locale = localeFromParam((await props.params).locale);
	return pageMetadata({
		...helpText[locale].faq.meta,
		path: "/faq",
	})(props);
}

export default async function Page({ params }: Props) {
	const locale = localeFromParam((await params).locale);
	const categories = faqCategoriesFor(locale);
	const faqItems = categories.flatMap((category) =>
		category.items.map(({ q, a }) => ({ q, a })),
	);
	return (
		<>
			<JsonLd data={faqSchema(faqItems, locale)} />
			<FaqPage
				categories={categories}
				text={helpText[locale].faq.page}
				labels={helpText[locale].common}
			/>
		</>
	);
}
