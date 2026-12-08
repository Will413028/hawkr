import type React from "react";
import "./StateRow.css";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { governanceErrorText } from "@/app/admin/merchants/[id]/GovernanceNotice";

export interface StateRowProps {
	loading: boolean;

	error: unknown;

	empty: boolean;

	emptyText: string;

	emptyAction?: React.ReactNode;
	colSpan: number;

	onRetry: () => void;
	children: React.ReactNode;
}

export default function StateRow({
	loading,
	error,
	empty,
	emptyText,
	emptyAction,
	colSpan,
	onRetry,
	children,
}: StateRowProps) {
	if (loading) {
		return (
			<tr>
				<td colSpan={colSpan} className="adm-state-row">
					載入中...
				</td>
			</tr>
		);
	}
	if (error) {
		return (
			<tr>
				<td colSpan={colSpan} className="adm-state-row adm-state-row--error">
					<div role="alert">
						{governanceErrorText(error, "載入失敗，請稍後重試。")}
					</div>
					<button
						type="button"
						className="btn adm-state-row__retry"
						onClick={onRetry}
					>
						<MaterialSymbol name="refresh" />
						重試
					</button>
				</td>
			</tr>
		);
	}
	if (empty) {
		return (
			<tr>
				<td colSpan={colSpan} className="adm-state-row">
					<div>{emptyText}</div>
					{emptyAction}
				</td>
			</tr>
		);
	}
	return <>{children}</>;
}
