import ProductEditorPage from "@/features/product-editor/ProductEditorPage";

export const metadata = { title: "編輯商品 — 賣家中心" };

export default async function Page({
	params,
}: {
	params: Promise<{ id: string }>;
}) {
	const { id } = await params;
	return (
		<ProductEditorPage productId={id} backHref="/seller-center/products" />
	);
}
