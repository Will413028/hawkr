import { SellerInvoiceDetailPage } from "@/features/seller-center/invoices";

export const metadata = { title: "發票詳情 — 賣家中心" };

export default async function Page({
	params,
}: {
	params: Promise<{ documentId: string }>;
}) {
	const { documentId } = await params;
	return <SellerInvoiceDetailPage documentId={documentId} />;
}
