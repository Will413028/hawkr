import { brandAssets } from "@/lib/media/public-assets";

type BrandLogoVariant = "horizontal" | "mark" | "grass";

type BrandLogoSize = "xs" | "sm" | "md" | "lg" | "xl" | "fill";
type BrandLogoSurface = "plain" | "soft" | "pill" | "solid";

interface BrandLogoProps {
	tone?: "dark" | "light";
	variant?: BrandLogoVariant;
	size?: BrandLogoSize;
	surface?: BrandLogoSurface;
	className?: string;

	loading?: "eager" | "lazy";
}

const SOURCES: Record<
	BrandLogoVariant,
	{
		src: string;

		darkSrc?: string;
		alt: string;
		width: number;
		height: number;
	}
> = {
	horizontal: {
		src: brandAssets.logoHorizontal,
		darkSrc: brandAssets.logoHorizontalLight,
		alt: "Hawkr",
		width: 502,
		height: 120,
	},
	mark: {
		src: brandAssets.logoMark,
		alt: "Hawkr",
		width: 120,
		height: 120,
	},
	grass: {
		src: brandAssets.logoGrass,
		alt: "Hawkr",
		width: 144,
		height: 144,
	},
};

export default function BrandLogo({
	tone = "dark",
	variant = "horizontal",
	size = "md",
	surface = "plain",
	className = "",
	loading,
}: BrandLogoProps) {
	const { src, darkSrc, alt, width, height } = SOURCES[variant];
	const classes = [
		"brand-logo",
		`brand-logo--${tone}`,
		`brand-logo--${variant}`,
		`brand-logo--size-${size}`,
		`brand-logo--surface-${surface}`,
		darkSrc ? "brand-logo--has-dark" : "",
		className,
	]
		.filter(Boolean)
		.join(" ");

	return (
		<span className={classes}>
			{/* biome-ignore lint/performance/noImgElement: Logo SVGs are local Figma exports and must keep their intrinsic ratio. */}
			<img
				src={src}
				alt={alt}
				width={width}
				height={height}
				className="brand-logo__lockup brand-logo__lockup--default"
				decoding="async"
				loading={loading}
				draggable={false}
				fetchPriority="low"
			/>
			{darkSrc && (
				/* biome-ignore lint/performance/noImgElement: same as above; CSS-controlled visibility */
				<img
					src={darkSrc}
					alt=""
					aria-hidden="true"
					width={width}
					height={height}
					className="brand-logo__lockup brand-logo__lockup--dark"
					decoding="async"
					loading={loading}
					draggable={false}
					fetchPriority="low"
				/>
			)}
		</span>
	);
}

export type {
	BrandLogoProps,
	BrandLogoSize,
	BrandLogoSurface,
	BrandLogoVariant,
};
