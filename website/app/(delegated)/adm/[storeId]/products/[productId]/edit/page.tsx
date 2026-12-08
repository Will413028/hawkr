import DelegatedProductEditPage from "@/features/delegated-operations/products/DelegatedProductEditPage";

export const metadata = { title: "編輯商品 — 代行工作區" };

export default async function Page({
	params,
}: {
	params: Promise<{ productId: string }>;
}) {
	const { productId } = await params;
	return <DelegatedProductEditPage productId={productId} />;
}
