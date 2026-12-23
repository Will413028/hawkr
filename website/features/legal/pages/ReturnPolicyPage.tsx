import { LegalPage } from "@/features/legal";
import DemoNotice from "@/features/legal/DemoNotice";
import { faqCategoriesFor } from "@/lib/content/help";
import legalText from "@/lib/content/legal/zh-TW.json";
import { defaultLocale } from "@/lib/intl/locales";
import { pageMetadata } from "@/lib/seo/metadata";

export const generateMetadata = pageMetadata(
	{
		title: legalText.returnPolicy.title,
		description: legalText.returnPolicy.metaDescription,
		path: "/return-policy",
	},
	{ robots: { index: true, follow: true } },
);

export default function ReturnPolicyPage() {
	const rules = faqCategoriesFor(defaultLocale)
		.filter((category) => category.id === "buyer-return")
		.flatMap((category) => category.items);

	return (
		<LegalPage
			solidCards
			title={legalText.returnPolicy.title}
			enTitle="Return and Refund Policy"
			lastUpdated="2026-12-24"
			description={legalText.returnPolicy.description}
			sections={[
				{
					id: "demo-notice",
					title: "一、示範專案說明",
					content: <DemoNotice />,
				},
				...rules.map((rule) => ({
					id: `return-${rule.id}`,
					title: rule.q,
					content: (
						<>
							<p>{rule.a}</p>
							{rule.steps ? (
								<ul>
									{rule.steps.map((step) => (
										<li key={step}>{step}</li>
									))}
								</ul>
							) : null}
							{rule.note ? <p>{rule.note}</p> : null}
						</>
					),
				})),
			]}
		/>
	);
}
