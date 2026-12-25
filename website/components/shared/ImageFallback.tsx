"use client";

import { useTranslations } from "next-intl";
import AppIcon from "@/components/shared/AppIcon";
import { cn } from "@/lib/utils/cn";

export interface ImageFallbackProps {
	className?: string;

	fill?: boolean;

	width?: number;
	height?: number;

	label?: string;
}

export default function ImageFallback({
	className,
	fill,
	width,
	height,
	label: labelProp,
}: ImageFallbackProps) {
	const te = useTranslations("errors.shell");
	const label = labelProp ?? te("imageUnavailable");
	const box = Math.min(width || Infinity, height || Infinity);
	const finiteBox = Number.isFinite(box) ? box : 0;
	const iconSize = fill
		? 64
		: Math.min(64, Math.max(20, Math.round((finiteBox || 64) * 0.45)));
	const showCaption = fill || finiteBox === 0 || finiteBox >= 120;

	return (
		<span
			role="img"
			aria-label={label}
			style={
				!fill && width && height
					? {
							inlineSize: `min(100%, ${width}px)`,
							aspectRatio: `${width} / ${height}`,
						}
					: undefined
			}
			className={cn(
				"flex flex-col items-center justify-center gap-1.5 bg-default-100 text-foreground-soft overflow-hidden",
				fill && "absolute inset-0",
				className,
			)}
		>
			<AppIcon name="image" size={iconSize} />
			{showCaption ? (
				<span className="px-2 text-center text-xs leading-tight">{label}</span>
			) : null}
		</span>
	);
}
