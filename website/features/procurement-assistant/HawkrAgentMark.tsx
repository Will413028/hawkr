import "@/styles/components/hawkr-agent-mark.css";
import BrandLogo from "@/components/shared/BrandLogo";

interface HawkrAgentMarkProps {
	label?: string;

	className?: string;

	hideBadge?: boolean;
}

export default function HawkrAgentMark({
	label,
	className = "assistant-mark",
	hideBadge = false,
}: HawkrAgentMarkProps) {
	return (
		<span
			className={className}
			{...(label
				? { role: "img" as const, "aria-label": label }
				: { "aria-hidden": true })}
		>
			<BrandLogo variant="mark" size="fill" />
			{hideBadge ? null : <small>AI</small>}
		</span>
	);
}
