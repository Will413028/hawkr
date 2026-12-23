import DelegatedCapabilityGate from "@/features/delegated-operations/components/DelegatedCapabilityGate";
import ProductEditorPage from "@/features/product-editor/ProductEditorPage";

export const metadata = { title: "上架新商品 — 代行工作區" };

export default async function Page({
	params,
}: {
	params: Promise<{ sessionId: string }>;
}) {
	const { sessionId } = await params;
	const backHref = `/adm/${encodeURIComponent(sessionId)}/products`;
	return (
		<DelegatedCapabilityGate
			area="products"
			level="write"
			reason="本次代行工作階段沒有「商品編輯」能力，無法建立商品。"
			backSegment="products"
			backLabel="返回商品列表"
		>
			<ProductEditorPage backHref={backHref} />
		</DelegatedCapabilityGate>
	);
}
