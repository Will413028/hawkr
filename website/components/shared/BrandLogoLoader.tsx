const AWNING_PATH =
	"M28 24H92L102 46A10.5 10.5 0 0 1 81 46A10.5 10.5 0 0 1 60 46A10.5 10.5 0 0 1 39 46A10.5 10.5 0 0 1 18 46Z";
const AWNING_STRIPE_PATH =
	"M81 24H92L102 46A10.5 10.5 0 0 1 81 46ZM39 24H60V46A10.5 10.5 0 0 1 39 46Z";

const COUNTER_PATH =
	"M36 60A7 7 0 0 1 43 67V76H77V67A7 7 0 0 1 91 67V101A7 7 0 0 1 77 101V90H43V101A7 7 0 0 1 29 101V67A7 7 0 0 1 36 60Z";

type BrandLogoTone = "brand" | "mono" | "on-light" | "on-dark";

interface BrandLogoLoaderProps {
	size?: number | "fit";
	className?: string;
	tone?: BrandLogoTone;
}

export default function BrandLogoLoader({
	size,
	className,
	tone = "brand",
}: BrandLogoLoaderProps) {
	const style =
		size === "fit"
			? { width: "100%", height: "100%" }
			: typeof size === "number"
				? { width: size, height: size }
				: undefined;
	const lineStyle =
		size === undefined ? undefined : { vectorEffect: "none" as const };

	const SOLID_TONE: Partial<Record<BrandLogoTone, string>> = {
		mono: "currentColor",
		"on-light": "var(--brand-logo-on-light)",
		"on-dark": "var(--brand-logo-on-dark)",
	};
	const solid = SOLID_TONE[tone];
	const blade = solid
		? ([solid, solid, solid, solid] as const)
		: ([
				"var(--color-brand-primary)",
				"var(--color-brand-secondary)",
				"var(--color-brand-secondary)",
				"var(--brand-logo-counter)",
			] as const);

	return (
		<div
			className={`il-logo ${className ?? ""}`.trim()}
			style={style}
			aria-hidden="true"
		>
			<svg
				className="il-logo__layer il-logo__line"
				viewBox="0 0 120 120"
				aria-hidden="true"
			>
				<path stroke={blade[0]} style={lineStyle} d={AWNING_PATH} />
				<path stroke={blade[3]} style={lineStyle} d={COUNTER_PATH} />
			</svg>
			<svg
				className="il-logo__layer il-logo__fill"
				viewBox="0 0 120 120"
				aria-hidden="true"
			>
				<g className="il-blade il-blade--awning">
					<path fill={blade[0]} d={AWNING_PATH} />
					<path fill={blade[1]} d={AWNING_STRIPE_PATH} />
				</g>
				<path
					className="il-blade il-blade--counter"
					fill={blade[3]}
					d={COUNTER_PATH}
				/>
			</svg>
		</div>
	);
}
