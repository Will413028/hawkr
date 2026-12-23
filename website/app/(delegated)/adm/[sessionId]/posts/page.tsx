import DelegatedCapabilityGate from "@/features/delegated-operations/components/DelegatedCapabilityGate";
import SellerPostsClient from "@/features/seller-center/posts/SellerPostsClient";

export const metadata = { title: "動態管理 — 代行工作區" };

export default function Page() {
	return (
		<DelegatedCapabilityGate
			area="posts"
			level="read"
			reason="本次工作階段沒有核發動態讀取權限，因此這裡看不到這家店的動態內容——這不代表這家店沒有動態。需要查看請返回 ADM 重新建立工作階段。"
		>
			<SellerPostsClient />
		</DelegatedCapabilityGate>
	);
}
