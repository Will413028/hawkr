"use client";

import { useMutation, useQuery } from "@connectrpc/connect-query";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { Button, Dialog } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import RevokeMeasureDialog from "../measures/[id]/RevokeMeasureDialog";
import { buildRevoke } from "../measures/measure-actions";

interface Props {
	measureId: string;
	onClose: () => void;
	onRestored: () => void;
}

export default function RestorePostDialog({
	measureId,
	onClose,
	onRestored,
}: Props) {
	const M = ModerationAdminService.method;
	const read = useQuery(
		M.getMeasure,
		{ id: measureId },
		{ staleTime: 0, refetchOnMount: "always" },
	);
	const revoke = useMutation(M.revokeMeasure);
	const measure = read.data?.measure;

	if (!measure) {
		return (
			<Dialog title="恢復貼文" closeLabel="關閉" onClose={onClose}>
				{read.isError ? (
					<div className="adm-operation-error" role="alert">
						<MaterialSymbol name="error" />
						<div>{connectErrorText(read.error, "措施讀取失敗")}</div>
						<Button variant="outline" onClick={() => void read.refetch()}>
							重試
						</Button>
					</div>
				) : (
					<p role="status">載入中...</p>
				)}
			</Dialog>
		);
	}
	return (
		<RevokeMeasureDialog
			measure={measure}
			impact={
				<div role="note" style={{ marginBottom: 16 }}>
					<p>
						撤銷這個措施會解除它對全部 {measure.contents.length}{" "}
						則內容（ID）的下架：
					</p>
					<ul>
						{measure.contents.map((ref) => (
							<li key={`${ref.kind}-${ref.id}`}>{ref.id}</li>
						))}
					</ul>
					{measure.liftReasonRequired && (
						<p>內容如果另外符合其他違規圖片，仍會維持下架。</p>
					)}
				</div>
			}
			onClose={onClose}
			onConfirm={async (reason, revokeFindings, correction) => {
				await revoke.mutateAsync(
					buildRevoke(measure, reason, revokeFindings, correction),
				);
				onRestored();
			}}
		/>
	);
}
