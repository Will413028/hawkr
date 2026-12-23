import ContactPage from "@/features/content/contact/ContactPage";
import { contactSubjectsFor, helpText } from "@/lib/content/help";
import { localeFromParam, pageMetadata } from "@/lib/seo/metadata";

type Props = { params: Promise<{ locale: string }> };

export async function generateMetadata(props: Props) {
	const locale = localeFromParam((await props.params).locale);
	return pageMetadata({
		...helpText[locale].contact.meta,
		path: "/contact",
	})(props);
}

export default async function Page({ params }: Props) {
	const locale = localeFromParam((await params).locale);
	return (
		<ContactPage
			text={helpText[locale].contact.page}
			subjects={contactSubjectsFor(locale)}
		/>
	);
}
