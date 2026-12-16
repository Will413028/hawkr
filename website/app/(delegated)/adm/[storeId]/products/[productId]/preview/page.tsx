import DelegatedProductPreviewPage from "@/features/delegated-operations/products/DelegatedProductPreviewPage";

export const metadata = { title: "買家視角預覽 — 代行工作區" };

export default async function Page({
	params,
}: {
	params: Promise<{ productId: string }>;
}) {
	const { productId } = await params;
	return <DelegatedProductPreviewPage productId={productId} />;
}
