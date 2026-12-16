import { brandAssets } from "@/lib/media/public-assets";
import { cn } from "@/lib/utils/cn";

export default function BrandWordmark({
	className,
	reveal = false,
}: {
	className?: string;

	reveal?: boolean;
}) {
	const colorLayer = (
		// biome-ignore lint/performance/noImgElement: static brand SVG in two overlaid layers (grey base + colour wipe); next/image's wrapper span fights the absolute positioning and mask.
		<img
			className="il-word__layer il-word__color"
			src={brandAssets.wordmark}
			alt=""
			aria-hidden="true"
		/>
	);

	return (
		<div className={cn("il-word", className)}>
			{/* biome-ignore lint/performance/noImgElement: see above. */}
			<img
				className="il-word__layer il-word__base"
				src={brandAssets.wordmark}
				alt=""
				aria-hidden="true"
			/>
			{reveal ? (
				<div className="il-word__reveal">{colorLayer}</div>
			) : (
				colorLayer
			)}
		</div>
	);
}
