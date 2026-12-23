import SellerGuidePage from "@/features/content/seller-guide/SellerGuidePage";
import { guideChaptersFor, helpText } from "@/lib/content/help";
import { localeFromParam, pageMetadata } from "@/lib/seo/metadata";

type Props = { params: Promise<{ locale: string }> };

export async function generateMetadata(props: Props) {
	const locale = localeFromParam((await props.params).locale);
	return pageMetadata({
		...helpText[locale].guide.meta,
		path: "/seller-guide",
	})(props);
}

export default async function Page({ params }: Props) {
	const locale = localeFromParam((await params).locale);
	return (
		<SellerGuidePage
			chapters={guideChaptersFor(locale)}
			text={helpText[locale].guide.page}
			labels={helpText[locale].common}
		/>
	);
}
