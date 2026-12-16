"use client";

import { Drawer } from "@/components/shared/Drawer";
import type { SellerCustomer } from "@/lib/seller/crm";
import CustomerDetailPanel from "./CustomerDetailPanel";

interface Props {
	open: boolean;

	customer: SellerCustomer | null;
	onClose: () => void;

	onMutated?: () => void;
}

export default function CustomerDetailDrawer({
	open,
	customer,
	onClose,
	onMutated,
}: Props) {
	return (
		<Drawer
			open={open}
			onClose={onClose}
			onMutated={onMutated}
			side="right"
			title="客戶詳情"
			className="max-w-2xl"
		>
			{customer ? (
				<CustomerDetailPanel buyerId={customer.id} summary={customer} />
			) : null}
		</Drawer>
	);
}
