"use client";

import { Drawer } from "@/components/shared/Drawer";
import DelegatedOrderDetailPanel from "./DelegatedOrderDetailPanel";

export default function DelegatedOrderDetailDrawer({
	orderNo,
	onClose,
}: {
	orderNo: string | null;
	onClose: () => void;
}) {
	return (
		<Drawer
			open={orderNo !== null}
			onClose={onClose}
			side="right"
			title="訂單詳情"
			className="max-w-md"
		>
			{orderNo ? (
				<DelegatedOrderDetailPanel key={orderNo} orderNo={orderNo} />
			) : null}
		</Drawer>
	);
}
