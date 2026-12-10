"use client";

import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";

export default function RevealRecipientDialog({
	open,
	orderNo,
	submitting,
	errorMessage,
	onClose,
	onSubmit,
}: {
	open: boolean;
	orderNo: string;
	submitting: boolean;
	errorMessage: string | null;
	onClose: () => void;
	onSubmit: () => void;
}) {
	const canSubmit = !submitting;

	return (
		<Dialog
			open={open}
			onClose={onClose}
			size="sm"
			title="查看完整收件資訊"
			description={`訂單 #${orderNo}`}
			footer={
				<>
					<Button
						variant="bordered"
						className="adm-quiet-button"
						onClick={onClose}
						disabled={submitting}
					>
						取消
					</Button>
					<Button
						color="primary"
						onClick={onSubmit}
						isLoading={submitting}
						loadingLabel="揭露中"
						disabled={!canSubmit}
					>
						確認查看
					</Button>
				</>
			}
		>
			<div className="adm-reveal-form">
				<p className="adm-reveal-form__hint">
					{
						"這是本次代行唯一會取得未遮罩收件資訊的動作，會以高風險等級寫入代行紀錄，並計入結束摘要的風險操作次數。"
					}
				</p>
				{errorMessage ? (
					<p className="adm-reveal-form__error" role="alert">
						{errorMessage}
					</p>
				) : null}
			</div>
		</Dialog>
	);
}
