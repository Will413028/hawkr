"use client";

import * as React from "react";
import { buildImageUrl } from "@/lib/media/cdn";
import { placeholders } from "@/lib/media/public-assets";
import { cn } from "@/lib/utils/cn";

type AvatarEntity = "buyer" | "seller";

type AvatarProps = {
	src?: string | null;

	name?: string | null;

	alt?: string;

	entity?: AvatarEntity;

	className?: string;

	fallbackClassName?: string;

	fallback?: "initial" | "placeholder" | "empty";

	loading?: "eager" | "lazy";

	fetchPriority?: "high" | "low" | "auto";

	size?: number;
};

function normalize(src: string | null | undefined): string {
	const trimmed = src?.trim() ?? "";
	if (!trimmed) return "";
	const lower = trimmed.toLowerCase();
	if (lower === "null" || lower === "undefined" || lower === "none") return "";
	return buildImageUrl(trimmed, "avatar");
}

const PLACEHOLDER_LAYER: React.CSSProperties = {
	backgroundImage: `url(${placeholders.buyerAvatar})`,
	backgroundSize: "cover",
	backgroundPosition: "center",
	backgroundRepeat: "no-repeat",
};

export default function Avatar({
	src,
	name,
	alt,
	entity = "seller",
	className,
	fallbackClassName,
	fallback,
	loading,
	fetchPriority,
	size = 80,
}: AvatarProps) {
	const resolved = React.useMemo(() => normalize(src), [src]);
	const [broken, setBroken] = React.useState(false);
	const [lastResolved, setLastResolved] = React.useState(resolved);
	if (lastResolved !== resolved) {
		setLastResolved(resolved);
		setBroken(false);
	}

	const imgRef = React.useRef<HTMLImageElement | null>(null);
	React.useEffect(() => {
		const img = imgRef.current;
		if (resolved && img?.complete && img.naturalWidth === 0) setBroken(true);
	}, [resolved]);

	const fallbackClasses = cn(className, fallbackClassName) || undefined;
	const altText = alt ?? name ?? "";
	const unnamed = entity === "buyer" && alt === undefined && !name?.trim();

	const strategy: NonNullable<AvatarProps["fallback"]> =
		entity === "seller"
			? "empty"
			: (fallback ?? (name?.trim() ? "initial" : "placeholder"));

	if (resolved && !broken) {
		return (
			// biome-ignore lint/performance/noImgElement: Avatars are user-supplied CDN paths, not statically known at build time.
			<img
				ref={imgRef}
				src={resolved}
				alt={altText}
				role={unnamed ? "img" : undefined}
				aria-label={unnamed ? "使用者頭像" : undefined}
				width={size}
				height={size}
				className={className}
				style={strategy === "placeholder" ? PLACEHOLDER_LAYER : undefined}
				decoding="async"
				loading={loading}
				fetchPriority={fetchPriority}
				referrerPolicy="no-referrer"
				onError={() => setBroken(true)}
			/>
		);
	}

	if (strategy === "initial" && name?.trim()) {
		const initial = name.trim().charAt(0).toUpperCase();
		return (
			<span
				className={fallbackClasses}
				role="img"
				aria-label={altText || name.trim()}
			>
				{initial}
			</span>
		);
	}

	if (strategy === "placeholder") {
		return (
			// biome-ignore lint/performance/noImgElement: Local placeholder PNG under public/.
			<img
				src={placeholders.buyerAvatar}
				alt={altText}
				role={unnamed ? "img" : undefined}
				aria-label={unnamed ? "使用者頭像" : undefined}
				width={size}
				height={size}
				className={className}
				decoding="async"
				loading={loading}
				fetchPriority={fetchPriority}
			/>
		);
	}

	return <span className={fallbackClasses} aria-hidden="true" />;
}
