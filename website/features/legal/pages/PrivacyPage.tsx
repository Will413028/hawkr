import { LegalPage } from "@/features/legal";
import DemoNotice from "@/features/legal/DemoNotice";
import { LegalBlocks } from "@/features/legal/documents/LegalBlocks";
import { KYC_PRIVACY_NOTICE } from "@/features/legal/documents/sellerKycNotice.gen";
import legalText from "@/lib/content/legal/zh-TW.json";
import { pageMetadata } from "@/lib/seo/metadata";

export const generateMetadata = pageMetadata(
	{
		title: "隱私政策",
		description: legalText.privacy.metaDescription,
		path: "/privacy",
	},
	{ robots: { index: true, follow: true } },
);

export default function PrivacyPage() {
	return (
		<LegalPage
			solidCards
			title="隱私政策"
			enTitle="Privacy Policy"
			lastUpdated="2026-12-26"
			description={legalText.privacy.description}
			sections={[
				{
					id: "demo-notice",
					title: "一、示範專案說明",
					content: <DemoNotice topic="隱私政策" />,
				},
				{
					id: "seller-kyc-notice",
					title: "二、賣家身分認證告知事項",
					content: (
						<>
							<p>{`本節版本：${KYC_PRIVACY_NOTICE.version}`}</p>
							<LegalBlocks blocks={KYC_PRIVACY_NOTICE.blocks} />
						</>
					),
				},
				{
					id: "post-view-statistics",
					title: "三、瀏覽統計",
					content: (
						<>
							<p>{legalText.privacy.postViews}</p>
							<p>{legalText.privacy.productViews}</p>
						</>
					),
				},
				{
					id: "assistant-chats",
					title: legalText.privacy.assistantChatsTitle,
					content: (
						<>
							{legalText.privacy.assistantChats.map((paragraph) => (
								<p key={paragraph}>{paragraph}</p>
							))}
						</>
					),
				},
			]}
		/>
	);
}
