"use client";

import type { SellerOrder } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	orderingAfterSaleSellerSuspended,
	orderingSellerRefundAction,
} from "@hawkr/ui-text/keys";
import * as React from "react";
import Button from "@/components/ui/Button";
import { useRefundCapability } from "@/lib/hooks/useSellerOrders";
import { useUiText } from "@/lib/i18n/ui-text";
import { refundableMinor, sellerMayRefund } from "@/lib/orders/after-sale";
import { SellerRefundDialog } from "./AfterSaleDialogs";
import { useRefundLedger } from "./useRefundLedger";

export default function SellerRefundAction({
	order,
	onMutated,
}: {
	order: SellerOrder;
	onMutated?: () => void;
}) {
	const ut = useUiText();
	const { canRefund, suspended } = useRefundCapability();
	const [open, setOpen] = React.useState(false);
	const ledger = useRefundLedger(order.orderNo);
	const payable = order.amounts?.payableAmount;
	const eligible = sellerMayRefund(order, { canHandle: canRefund });
	return (
		<>
			{eligible ? (
				<div className="flex flex-col items-end gap-2">
					<Button
						size="sm"
						variant="bordered"
						color="default"
						disabled={suspended}
						onClick={() => setOpen(true)}
					>
						{ut(orderingSellerRefundAction())}
					</Button>
					{suspended ? (
						<p className="m-0 text-sm text-danger-700" role="alert">
							{ut(orderingAfterSaleSellerSuspended())}
						</p>
					) : null}
				</div>
			) : null}
			{open ? (
				<SellerRefundDialog
					orderNo={order.orderNo}
					currency={payable?.currencyCode ?? "TWD"}
					refundable={refundableMinor(payable, order.refunds)}
					ledger={ledger}
					onClose={() => {
						setOpen(false);
						onMutated?.();
					}}
				/>
			) : null}
		</>
	);
}
