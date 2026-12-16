export const COMPACT_BACK_CONTROL_CLASSNAME =
	"inline-flex items-center gap-1.5 h-11 min-w-11 justify-center pl-2.5 pr-3.5 rounded-hk-pill border border-hk-border-soft bg-hk-surface-glass text-hk-body text-sm font-semibold no-underline transition-colors motion-reduce:transition-none hover:text-hk-primary hover:bg-hk-surface-glass-hover";

export const COMPACT_BACK_CONTROL_LABEL = "返回";

export function CompactBackIcon() {
	return (
		<svg
			width="18"
			height="18"
			viewBox="0 0 24 24"
			fill="none"
			stroke="currentColor"
			strokeWidth="2.2"
			strokeLinecap="round"
			strokeLinejoin="round"
			aria-hidden="true"
		>
			<path d="m15 18-6-6 6-6" />
		</svg>
	);
}
