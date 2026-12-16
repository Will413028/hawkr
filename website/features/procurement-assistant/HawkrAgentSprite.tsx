import BrandLogo from "@/components/shared/BrandLogo";
import BrandLogoLoader from "@/components/shared/BrandLogoLoader";
import { cn } from "@/lib/utils/cn";
import { type AgentMotionState, spriteMotion } from "./agent-motion";

interface HawkrAgentSpriteProps {
	state: AgentMotionState;

	size?: number;

	disabled?: boolean;

	label?: string;
	className?: string;
}

export default function HawkrAgentSprite({
	state,
	size,
	disabled = false,
	label,
	className,
}: HawkrAgentSpriteProps) {
	if (disabled) return null;

	const motion = spriteMotion(state);
	const resolvedLabel = label ?? motion.label;
	const decorative = resolvedLabel === "";

	return (
		<span
			className={cn("hawkr-agent-sprite", className)}
			data-motion={state}
			style={{
				display: "inline-block",
				...(size === undefined ? null : { width: size, height: size }),
			}}
			{...(decorative
				? { "aria-hidden": true }
				: { role: "img" as const, "aria-label": resolvedLabel })}
		>
			{motion.loop ? (
				<BrandLogoLoader size="fit" />
			) : (
				<BrandLogo variant="mark" size="fill" />
			)}
		</span>
	);
}
