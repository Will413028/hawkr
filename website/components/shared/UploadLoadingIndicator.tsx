"use client";

import { useTranslations } from "next-intl";
import type * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import { cn } from "@/lib/utils/cn";

export interface UploadLoadingIndicatorProps
	extends Omit<React.HTMLAttributes<HTMLSpanElement>, "children" | "role"> {
	size?: number;

	active?: boolean;
	ariaLabel?: string;
}

export default function UploadLoadingIndicator({
	size = 18,
	active = true,
	ariaLabel,
	className,
	...props
}: UploadLoadingIndicatorProps) {
	const t = useTranslations("upload");
	return (
		<span
			{...props}
			role="status"
			aria-label={ariaLabel ?? t("uploadingLabel")}
			className={cn("inline-flex items-center justify-center", className)}
		>
			<AppIcon
				name="upload"
				size={size}
				className={
					active ? "animate-pulse motion-reduce:animate-none" : undefined
				}
			/>
		</span>
	);
}
