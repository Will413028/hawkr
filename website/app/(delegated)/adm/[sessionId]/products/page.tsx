import DelegatedCapabilityGate from "@/features/delegated-operations/components/DelegatedCapabilityGate";
import { ProductsPage } from "@/features/seller-center/products";

export const metadata = { title: "商品管理 — 代行工作區" };

export default function Page() {
	return (
		<DelegatedCapabilityGate
			area="products"
			level="read"
			reason="本次工作階段沒有核發商品讀取權限，因此這裡看不到這家店的商品——這不代表這家店沒有商品。需要查看請返回 ADM 重新建立工作階段。"
		>
			<ProductsPage />
		</DelegatedCapabilityGate>
	);
}
