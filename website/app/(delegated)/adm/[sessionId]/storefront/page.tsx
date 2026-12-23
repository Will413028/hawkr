import DelegatedCapabilityGate from "@/features/delegated-operations/components/DelegatedCapabilityGate";
import SellerProfileClient from "@/features/seller-center/profile/SellerProfileClient";

export const metadata = { title: "商店設定 — 代行工作區" };

export default function Page() {
	return (
		<DelegatedCapabilityGate
			area="storefront"
			level="read"
			reason="本次工作階段沒有核發店面讀取權限，因此看不到也改不了這家店的商店設定。需要調整請返回 ADM 重新建立工作階段。"
		>
			<SellerProfileClient />
		</DelegatedCapabilityGate>
	);
}
