"use client";

import AppIcon from "@/components/shared/AppIcon";
import { BackLink } from "@/components/shared/BackLink";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import CustomerDetailPanel from "./CustomerDetailPanel";

export default function CustomerDetailClient({ buyerId }: { buyerId: string }) {
	return (
		<SellerPageShell
			className="seller-customer-detail"
			title="客戶詳情"
			toolbar={
				<BackLink
					fallbackHref="/seller-center/customers"
					className="seller-customer-detail__back"
				>
					<AppIcon name="arrow-left" size={16} />
					返回客戶管理
				</BackLink>
			}
		>
			<CustomerDetailPanel buyerId={buyerId} />
		</SellerPageShell>
	);
}
