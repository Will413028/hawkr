import DelegatedCapabilityGate from "@/features/delegated-operations/components/DelegatedCapabilityGate";
import PostComposeClient from "@/features/seller-center/posts/PostComposeClient";

export const metadata = { title: "新增貼文 — 代行工作區" };

export default function Page() {
	return (
		<DelegatedCapabilityGate
			capability="posts.write"
			reason="本次工作階段沒有核發動態編輯權限，無法替這家店建立動態。需要發布請返回 ADM 重新建立工作階段。"
			backSegment="posts"
			backLabel="返回動態管理"
		>
			<PostComposeClient />
		</DelegatedCapabilityGate>
	);
}
