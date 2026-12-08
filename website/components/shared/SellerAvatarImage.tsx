"use client";

import Avatar from "@/components/shared/Avatar";
import { cn } from "@/lib/utils/cn";

type SellerAvatarImageProps = {
	src?: string | null;
	alt?: string;
	className?: string;
	loading?: "eager" | "lazy";

	variant?: "default" | "identity";
};

const SELLER_IDENTITY_IMAGE =
	"seller-identity-avatar-image bg-[var(--hkui-primary)]";

export default function SellerAvatarImage({
	src,
	alt = "",
	className,
	loading,
	variant = "default",
}: SellerAvatarImageProps) {
	return (
		<Avatar
			src={src}
			alt={alt}
			className={cn(className, variant === "identity" && SELLER_IDENTITY_IMAGE)}
			entity="seller"
			fallback="empty"
			loading={loading}
		/>
	);
}
