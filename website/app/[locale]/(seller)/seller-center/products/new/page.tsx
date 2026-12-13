import ProductEditorPage from "@/features/product-editor/ProductEditorPage";

export const metadata = { title: "新增商品 — 賣家中心" };

export default function Page() {
	return <ProductEditorPage backHref="/seller-center/products" />;
}
