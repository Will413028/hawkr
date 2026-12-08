export default function WarningNotice({
	children,
}: {
	children: React.ReactNode;
}) {
	return (
		<p
			role="status"
			className="m-0 flex flex-wrap items-center gap-x-3 gap-y-1 rounded-hkui-md bg-warning-50 px-3.5 py-2.5 text-[0.8125rem] font-semibold text-warning-700 dark:bg-[#a9842c]/26 dark:text-[#d6c27e]"
		>
			{children}
		</p>
	);
}
