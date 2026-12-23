import HelpPage from "@/features/account/screens/help/HelpPage";
import { helpText } from "@/lib/content/help";
import { localeFromParam } from "@/lib/seo/metadata";

type Props = { params: Promise<{ locale: string }> };

export async function generateMetadata({ params }: Props) {
	const locale = localeFromParam((await params).locale);
	return { title: helpText[locale].help.title };
}

export default async function Page({ params }: Props) {
	return <HelpPage locale={localeFromParam((await params).locale)} />;
}
