import DelegatedCapabilityGate from "@/features/delegated-operations/components/DelegatedCapabilityGate";
import ProductEditorPage from "@/features/product-editor/ProductEditorPage";

export const metadata = { title: "編輯商品 — 代行工作區" };

export default async function Page({
	params,
}: {
	params: Promise<{ sessionId: string; productId: string }>;
}) {
	const { sessionId, productId } = await params;
	const backHref = `/adm/${encodeURIComponent(sessionId)}/products`;
	return (
		<DelegatedCapabilityGate
			area="products"
			level="read"
			reason="本次工作階段沒有核發商品讀取權限，因此這裡看不到這件商品。需要查看請返回 ADM 重新建立工作階段。"
			backSegment="products"
			backLabel="返回商品列表"
		>
			<ProductEditorPage productId={productId} backHref={backHref} />
		</DelegatedCapabilityGate>
	);
}
