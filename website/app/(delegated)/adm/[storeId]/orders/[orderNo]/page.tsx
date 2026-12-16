import DelegatedOrderDetailRoute from "@/features/delegated-operations/orders/DelegatedOrderDetailRoute";

export const metadata = { title: "訂單詳情 — 代行工作區" };

export default async function Page({
	params,
}: {
	params: Promise<{ storeId: string; orderNo: string }>;
}) {
	const { storeId, orderNo } = await params;
	return <DelegatedOrderDetailRoute storeId={storeId} orderNo={orderNo} />;
}
