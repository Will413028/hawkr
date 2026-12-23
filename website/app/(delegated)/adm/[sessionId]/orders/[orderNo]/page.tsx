import DelegatedCapabilityGate from "@/features/delegated-operations/components/DelegatedCapabilityGate";
import OrderDetailClient from "@/features/seller-center/orders/OrderDetailClient";
import { messagesFor } from "@/lib/intl/config";
import { defaultLocale } from "@/lib/intl/locales";

const text = messagesFor(defaultLocale).sellerOrders;

export const metadata = { title: "訂單詳情 — 代行工作區" };

export default async function Page({
	params,
}: {
	params: Promise<{ orderNo: string }>;
}) {
	const { orderNo } = await params;
	return (
		<DelegatedCapabilityGate
			area="orders"
			level="read"
			reason={text.delegatedGateReason}
		>
			<OrderDetailClient orderNo={decodeURIComponent(orderNo)} />
		</DelegatedCapabilityGate>
	);
}
