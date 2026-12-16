"use client";

import { useMutation, useQuery } from "@connectrpc/connect-query";
import { SellerGovernanceAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/governance_pb";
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
	const G = SellerGovernanceAdminService.method;
	const read = useQuery(
		G.getMeasure,
		{ id: measureId },
		{ staleTime: 0, refetchOnMount: "always" },
	);
	const revoke = useMutation(G.revokeMeasure);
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
						撤銷這個措施會恢復它涵蓋的全部 {measure.contents.length}{" "}
						則內容（ID）：
					</p>
					<ul>
						{measure.contents.map((ref) => (
							<li key={`${ref.kind}-${ref.id}`}>{ref.id}</li>
						))}
					</ul>
				</div>
			}
			onClose={onClose}
			onConfirm={async (reason, revokeFindings) => {
				await revoke.mutateAsync(buildRevoke(measure, reason, revokeFindings));
				onRestored();
			}}
		/>
	);
}
