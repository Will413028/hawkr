import { MaterialSymbol } from "@hawkr/icons/material-symbol";

export default function UnavailableOperationsNotice({
	operations,
}: {
	operations: string[];
}) {
	if (operations.length === 0) return null;
	return (
		<section className="invoice-unavailable-notice" role="status">
			<MaterialSymbol name="info" />
			<div>
				<p className="invoice-unavailable-notice__title">這一頁目前只能檢視</p>
				<p className="invoice-unavailable-notice__text">
					下列動作的後端端點尚未上線，因此本頁不提供對應按鈕：
					{operations.join("、")}。
				</p>
			</div>
		</section>
	);
}
