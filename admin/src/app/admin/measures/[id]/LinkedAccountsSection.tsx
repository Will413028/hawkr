"use client";

import type {
	LinkedAccount,
	Measure,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import Link from "next/link";
import {
	AccountReference,
	StoreReference,
} from "@/components/reference/Reference";
import { Button } from "@/components/UI";
import { linkedIdentityLabel } from "../../merchants/[id]/measure";

export default function LinkedAccountsSection({
	measure,
	onCreateLinked,
	onMarkReviewed,
}: {
	measure: Pick<Measure, "id" | "linkedAccounts">;

	onCreateLinked: (sourceMeasureId: string, account: LinkedAccount) => void;

	onMarkReviewed: (measureId: string, account: LinkedAccount) => void;
}) {
	if (measure.linkedAccounts.length === 0) return null;
	return (
		<section
			className="detail-card"
			aria-labelledby="measure-detail-linked-title"
		>
			<div className="section-title">
				<MaterialSymbol name="add_link" />
				<h2 id="measure-detail-linked-title">相同身分的其他帳號</h2>
			</div>
			<div className="card-body" style={{ overflowX: "auto" }}>
				<table className="tab-table">
					<thead>
						<tr>
							<th>帳號</th>
							<th>店號</th>
							<th>命中的身分類別</th>
							<th>狀態</th>
						</tr>
					</thead>
					<tbody>
						{measure.linkedAccounts.map((row) => (
							<tr key={row.accountId} id={`linked-account-${row.accountId}`}>
								<td>
									<AccountReference id={row.accountId} />
								</td>
								<td>
									<StoreReference id={row.storeId} code={row.storeCode} />
								</td>
								<td>{linkedIdentityLabel(row.matchedIdentity)}</td>
								<td>
									{row.linkedMeasureId ? (
										<>
											已建立關聯終止（措施{" "}
											<Link href={`/admin/measures/${row.linkedMeasureId}`}>
												{row.linkedMeasureId}
											</Link>
											）
										</>
									) : row.canCreateLinkedTermination ? (
										<Button
											variant="outline"
											onClick={() => onCreateLinked(measure.id, row)}
										>
											建立關聯終止
										</Button>
									) : row.sharedBankAccountPending ? null : (
										"-"
									)}
									{row.sharedBankAccountPending && (
										<Button
											variant="outline"
											onClick={() => onMarkReviewed(measure.id, row)}
										>
											標為已檢視
										</Button>
									)}
								</td>
							</tr>
						))}
					</tbody>
				</table>
			</div>
		</section>
	);
}
