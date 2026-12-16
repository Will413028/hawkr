"use client";

import AppIcon from "@/components/shared/AppIcon";
import { normalizeWebsiteUrl } from "@/lib/seller/website-url";

interface SellerWebsiteLinkProps {
	href: string;
}

export default function SellerWebsiteLink({ href }: SellerWebsiteLinkProps) {
	return (
		<a
			href={normalizeWebsiteUrl(href)}
			target="_blank"
			rel="noopener noreferrer"
			className="hkui-seller-profile__meta-item hkui-seller-profile__meta-item--website"
			aria-label="訪問官網"
			title="訪問官網"
		>
			<AppIcon
				name="discovery"
				size={16}
				style={{ color: "var(--hkui-primary)" }}
			/>
		</a>
	);
}
