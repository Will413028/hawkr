import { cn } from "@/lib/utils/cn";

export function DrawerSkeleton({
	rows = 2,
	className,
}: {
	rows?: number;
	className?: string;
}) {
	return (
		<div
			className={cn("flex min-w-0 w-full flex-col gap-5", className)}
			aria-busy="true"
			role="status"
		>
			<div className="flex items-center gap-3">
				<span className="size-14 shrink-0 animate-pulse rounded-hkui-lg bg-hk-surface-muted motion-reduce:animate-none dark:bg-[var(--page-skeleton-bone)]" />
				<div className="flex min-w-0 flex-1 flex-col gap-1.5">
					<span className="h-3 w-1/2 animate-pulse rounded-sm bg-hk-surface-muted motion-reduce:animate-none dark:bg-[var(--page-skeleton-bone)]" />
					<span className="h-3 w-1/4 animate-pulse rounded-sm bg-hk-surface-muted motion-reduce:animate-none dark:bg-[var(--page-skeleton-bone)]" />
				</div>
			</div>
			{Array.from({ length: rows }, (_, i) => i + 1).map((row) => (
				<div
					key={row}
					className="h-24 animate-pulse rounded-hkui-lg bg-hk-surface-muted motion-reduce:animate-none dark:bg-[var(--page-skeleton-bone)]"
				/>
			))}
			<span className="sr-only">載入中</span>
		</div>
	);
}
