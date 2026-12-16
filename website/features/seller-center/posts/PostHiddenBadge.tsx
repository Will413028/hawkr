export function PostHiddenBadge() {
	return (
		<span className="inline-flex items-center gap-1.5 whitespace-nowrap rounded-full bg-danger-50 px-2 py-0.5 text-[0.6875rem] font-bold text-danger-700 dark:bg-[#b45644]/26 dark:text-[#e6b8a6]">
			<span
				className="inline-block h-1.5 w-1.5 rounded-full bg-danger-700 dark:bg-[#d49682]"
				aria-hidden="true"
			/>
			平台下架
		</span>
	);
}
