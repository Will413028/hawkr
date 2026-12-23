import DelegatedCapabilityGate from "@/features/delegated-operations/components/DelegatedCapabilityGate";
import PostEditClient from "@/features/seller-center/posts/PostEditClient";
import { messagesFor } from "@/lib/intl/config";
import { defaultLocale } from "@/lib/intl/locales";

const text = messagesFor(defaultLocale).seller.postComposer;

export default async function Page({
	params,
}: {
	params: Promise<{ postId: string }>;
}) {
	const { postId } = await params;
	return (
		<DelegatedCapabilityGate
			area="posts"
			level="write"
			reason={text.gateEditReason}
			backSegment="posts"
			backLabel={text.gateBack}
		>
			<PostEditClient id={postId} />
		</DelegatedCapabilityGate>
	);
}
