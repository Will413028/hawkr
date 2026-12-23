"use client";

import type { BuyerOrder } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { orderingBuyerOrderCancelQuoteNotice } from "@hawkr/ui-text/keys";
import SellerChatButton from "@/features/seller/components/SellerChatButton";
import { useUiText } from "@/lib/i18n/ui-text";

export default function QuoteCancelNotice({
	order,
	onChatOpen,
}: {
	order: BuyerOrder;
	onChatOpen?: () => void;
}) {
	const ut = useUiText();
	return (
		<div className="flex flex-col gap-2">
			<p className="m-0 text-sm text-hk-body">
				{ut(orderingBuyerOrderCancelQuoteNotice())}
			</p>
			{order.store ? (
				<SellerChatButton sellerId={order.store.id} onOpen={onChatOpen} />
			) : null}
		</div>
	);
}
