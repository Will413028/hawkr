"use client";

import * as React from "react";
import Link from "@/components/shared/Link";
import Button from "@/components/ui/Button";
import { formatTaipeiDate } from "@/lib/date/taipei";
import { invoiceErrorCopy } from "@/lib/invoices/errorCopy";
import type { SellerTaxProfile } from "@/lib/invoices/seller-types";
import type { TaxSubmitBlocker } from "../taxSubmitGate";

const TERMS_HREF = "/seller-center/invoices/self-issue-terms";

interface Props {
	blocker: TaxSubmitBlocker | null;
	profile: SellerTaxProfile | null;

	submitting: boolean;

	error: unknown;
	onSubmit: (acceptedTerms: boolean) => void;
}

function blockerCopy(
	blocker: Exclude<TaxSubmitBlocker, "not-editable">,
	cooldownUntilText: string,
): { title: string; description: string } {
	switch (blocker) {
		case "not-started":
			return {
				title: "還沒有稅務身分資料",
				description:
					"請在上方填寫稅籍資料並上傳稅籍證明文件，存檔後就能送出審核。",
			};
		case "identity-incomplete":
			return {
				title: "稅籍資料還沒填完",
				description:
					"申請類型、法定名稱、負責人與地址都要填；自述「應開立統一發票」時還需要統一編號。",
			};
		case "evidence-missing":
			return {
				title: "還沒有稅籍證明文件",
				description:
					"請在上方的「稅籍證明文件」至少上傳一份，存檔後就能送出審核。",
			};
		case "cooldown":
			return {
				title: "還在重新申請的冷卻期間",
				description: cooldownUntilText
					? `可於 ${cooldownUntilText} 後重新送出審核。`
					: "冷卻結束後才能再次送出審核。",
			};
	}
}

export function TaxSubmitSection({
	blocker,
	profile,
	submitting,
	error,
	onSubmit,
}: Props) {
	const [accepted, setAccepted] = React.useState(false);

	const cooldownUntilText = profile?.reapplyCooldownUntil
		? formatTaipeiDate(profile.reapplyCooldownUntil)
		: "";

	if (blocker === "not-editable") return null;
	if (blocker !== null) {
		const copy = blockerCopy(blocker, cooldownUntilText);
		return (
			<section role="status" className="seller-card flex flex-col gap-2 p-6">
				<strong className="text-base font-bold">{copy.title}</strong>
				<p className="m-0 text-sm text-[var(--hkui-foreground-soft)]">
					{copy.description}
				</p>
			</section>
		);
	}

	const termsVersion = profile?.selfIssueAttestation.currentTermsVersion ?? "";
	const copy = invoiceErrorCopy(error);

	return (
		<section className="seller-card">
			<header className="seller-card__head">
				<h2>送出審核</h2>
			</header>
			<div className="flex flex-col gap-[var(--hkui-space-3)] p-6 pt-0">
				<p className="m-0 text-sm text-[var(--hkui-foreground-soft)]">
					送出後平台會開始審核，期間資料無法修改。審核完成前，這段期間的發票由你自行開立與交付。
				</p>

				<ul className="m-0 flex list-disc flex-col gap-1 pl-5 text-[0.8125rem] text-[var(--hkui-foreground-soft)]">
					<li>
						審核完成前，你是這些訂單的發票銷售人，發票由你自行開立並交付買家。
					</li>
					<li>發票抬頭與統一編號使用你的稅籍資料，Hawkr 不會另行開立。</li>
					<li>審核期間平台會限制待審接單量，完成審核後自動恢復。</li>
					<li>逾期未完成審核會暫停接受新訂單，補齊後可申請重新審核。</li>
				</ul>

				<label className="seller-cert__checkbox">
					<input
						type="checkbox"
						checked={accepted}
						disabled={submitting}
						onChange={(e) => setAccepted(e.target.checked)}
					/>
					<div>
						<strong>我已閱讀並同意自行開票責任條款</strong>
						<small>
							{termsVersion ? `條款版本 ${termsVersion}。` : ""}
							<Link href={TERMS_HREF} className="underline">
								閱讀完整條款
							</Link>
						</small>
					</div>
				</label>

				{copy ? (
					<p role="alert" className="m-0 text-sm text-danger-700">
						{copy.title}
						{copy.description ? ` ${copy.description}` : ""}

						{cooldownUntilText ? ` 可於 ${cooldownUntilText} 後再試。` : ""}
					</p>
				) : null}

				<div>
					<Button
						size="lg"
						disabled={!accepted || submitting}
						isLoading={submitting}
						loadingLabel="送出中"
						onClick={() => onSubmit(accepted)}
					>
						送出審核
					</Button>
				</div>
			</div>
		</section>
	);
}

export default TaxSubmitSection;
