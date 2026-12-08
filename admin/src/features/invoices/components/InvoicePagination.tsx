import { Button } from "@/components/UI";

export default function InvoicePagination({
	page,
	total,
	pageSize,
	onPage,
}: {
	page: number;
	total: number;
	pageSize: number;
	onPage: (p: number) => void;
}) {
	const totalPages = Math.max(1, Math.ceil(total / pageSize));
	if (totalPages <= 1) return null;
	return (
		<div className="invoice-pagination">
			<Button
				variant="outline"
				size="sm"
				disabled={page === 1}
				onClick={() => onPage(Math.max(1, page - 1))}
			>
				上一頁
			</Button>
			<span>
				第 {page} / {totalPages} 頁，共 {total} 筆
			</span>
			<Button
				variant="outline"
				size="sm"
				disabled={page >= totalPages}
				onClick={() => onPage(Math.min(totalPages, page + 1))}
			>
				下一頁
			</Button>
		</div>
	);
}
