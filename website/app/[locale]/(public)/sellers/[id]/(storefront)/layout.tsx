import { notFound } from "next/navigation";
import type { ReactNode } from "react";
import AppDownloadBannerV2 from "@/features/seller/components/AppDownloadBannerV2";
import SellerPageShell from "@/features/seller/components/SellerPageShell";
import SellerProfileV2 from "@/features/seller/components/SellerProfileV2";
import { getCachedStore } from "@/lib/api/cached";

export default async function StorefrontTabsLayout({
	children,
	params,
}: {
	children: ReactNode;
	params: Promise<{ id: string }>;
}) {
	const { id } = await params;
	const seller = await getCachedStore(id);
	if (!seller) {
		notFound();
	}

	return (
		<SellerPageShell>
			<div className="seller-tab-frame seller-public-tab-frame">
				<SellerProfileV2 seller={seller} sellerId={id} />
				<AppDownloadBannerV2 deepLink={`hawkr://seller/${id}`} />
				{children}
			</div>
		</SellerPageShell>
	);
}
