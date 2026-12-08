"use client";

import { Drawer } from "@/components/shared/Drawer";
import OrderDetailClient from "./OrderDetailClient";

interface Props {
	open: boolean;

	orderNo: string | null;
	onClose: () => void;

	onMutated?: () => void;
}

export default function SellerOrderDetailDrawer({
	open,
	orderNo,
	onClose,
	onMutated,
}: Props) {
	return (
		<Drawer
			open={open}
			onClose={onClose}
			onMutated={onMutated}
			side="right"
			title="訂單詳情"
			className="max-w-lg"
		>
			{orderNo ? <OrderDetailClient orderNo={orderNo} bare /> : null}
		</Drawer>
	);
}
