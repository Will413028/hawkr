import DelegatedCapabilityGate from "@/features/delegated-operations/components/DelegatedCapabilityGate";
import PostComposeClient from "@/features/seller-center/posts/PostComposeClient";
import { messagesFor } from "@/lib/intl/config";
import { defaultLocale } from "@/lib/intl/locales";

const text = messagesFor(defaultLocale).seller.postComposer;

export const metadata = { title: "新增貼文 — 代行工作區" };

export default function Page() {
	return (
		<DelegatedCapabilityGate
			area="posts"
			level="write"
			reason={text.gateCreateReason}
			backSegment="posts"
			backLabel={text.gateBack}
		>
			<PostComposeClient />
		</DelegatedCapabilityGate>
	);
}
