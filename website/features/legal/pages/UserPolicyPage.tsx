import { LegalPage } from "@/features/legal";
import DemoNotice from "@/features/legal/DemoNotice";
import legalText from "@/lib/content/legal/zh-TW.json";
import { pageMetadata } from "@/lib/seo/metadata";

export const generateMetadata = pageMetadata(
	{
		title: "使用者政策",
		description: legalText.userPolicy.metaDescription,
		path: "/user-policy",
	},
	{ robots: { index: true, follow: true } },
);

export default function UserPolicyPage() {
	return (
		<LegalPage
			solidCards
			title="使用者政策"
			enTitle="User Policy / Acceptable Use Policy"
			lastUpdated="2026-12-24"
			description="本站是作品集的示範專案，本頁只用來展示使用者政策的版面。"
			sections={[
				{
					id: "demo-notice",
					title: "一、示範專案說明",
					content: (
						<>
							<DemoNotice topic="使用者政策" />
						</>
					),
				},
			]}
		/>
	);
}
