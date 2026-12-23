import DelegatedCapabilityGate from "@/features/delegated-operations/components/DelegatedCapabilityGate";
import { SellerOrdersPage } from "@/features/seller-center/orders";
import { messagesFor } from "@/lib/intl/config";
import { defaultLocale } from "@/lib/intl/locales";

const text = messagesFor(defaultLocale).sellerOrders;

export const metadata = { title: "訂單管理 — 代行工作區" };

export default function Page() {
	return (
		<DelegatedCapabilityGate
			area="orders"
			level="read"
			reason={text.delegatedGateReason}
		>
			<SellerOrdersPage />
		</DelegatedCapabilityGate>
	);
}
