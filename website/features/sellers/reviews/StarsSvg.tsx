const STAR_PATH =
	"M12 2l3.09 6.26L22 9.27l-5 4.87 1.18 6.88L12 17.77l-6.18 3.25L7 14.14 2 9.27l6.91-1.01L12 2z";

export function StarsSvg({
	count,
	size = 18,
}: {
	count: number;
	size?: number;
}) {
	return (
		<>
			{[1, 2, 3, 4, 5].map((s) => (
				<svg
					aria-hidden="true"
					key={s}
					width={size}
					height={size}
					viewBox="0 0 24 24"
					fill={s <= count ? "var(--accent-warm)" : "#ddd"}
					stroke="none"
				>
					<path d={STAR_PATH} />
				</svg>
			))}
		</>
	);
}
