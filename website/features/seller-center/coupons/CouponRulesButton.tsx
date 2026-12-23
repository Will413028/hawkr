"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import { Dialog } from "@/components/ui/Dialog";

interface Rule {
	q: string;
	a: React.ReactNode;
}

function CampaignLimitAnswer() {
	const t = useTranslations("sellerCenter.coupons");
	return <p className="m-0">{t("campaignLimitAnswer")}</p>;
}

function SellerVsPlatformAnswer() {
	const t = useTranslations("sellerCenter.coupons");
	return <p className="m-0">{t("sellerVsPlatformAnswer")}</p>;
}

function AudienceAnswer() {
	const t = useTranslations("sellerCenter.coupons");
	return (
		<ul className="m-0 flex list-disc flex-col gap-1.5 pl-5">
			<li>{t("audienceAll")}</li>
			<li>{t("audienceMembers")}</li>
			<li>{t("audienceSpecific")}</li>
			<li>{t("audienceLimit")}</li>
		</ul>
	);
}

const RULES: Rule[] = [
	{
		q: "每店最多能有幾種優惠券？",
		a: <CampaignLimitAnswer />,
	},
	{
		q: "折抵金額與門檻有什麼限制？",
		a: (
			<ul className="m-0 flex list-disc flex-col gap-1.5 pl-5">
				<li>所有金額皆為整數，不可填小數或負數。</li>
				<li>現金折抵：折抵金額需大於 0。</li>
				<li>
					折扣百分比：填
					1–99，且必須設定「單次折抵上限」，避免大額訂單被過度折抵。
				</li>
				<li>最低消費門檻：填 0 代表不限金額，不可為負數。</li>
			</ul>
		),
	},
	{
		q: "誰可以領取與使用？",
		a: <AudienceAnswer />,
	},
	{
		q: "生效時間怎麼算？",
		a: (
			<p className="m-0">
				需設定開始與到期時間，開始時間不可晚於到期時間，可使用到到期當日
				23:59。期間外的優惠券買家端會自動隱藏、無法使用。
			</p>
		),
	},
	{
		q: "賣家券和平台券有什麼不同？",
		a: <SellerVsPlatformAnswer />,
	},
];

export default function CouponRulesButton() {
	const [open, setOpen] = React.useState(false);
	const [expanded, setExpanded] = React.useState<Set<number>>(
		() => new Set([0]),
	);

	const toggle = (idx: number) =>
		setExpanded((prev) => {
			const next = new Set(prev);
			if (next.has(idx)) next.delete(idx);
			else next.add(idx);
			return next;
		});

	return (
		<>
			<button
				type="button"
				aria-label="查看優惠券發放規則"
				onClick={() => setOpen(true)}
				className="inline-grid size-6 shrink-0 place-items-center rounded-full border border-hk-border-soft bg-hk-surface-card text-hk-muted transition-colors duration-150 hover:border-hk-primary hover:text-hk-primary focus-visible:outline-none focus-visible:[box-shadow:var(--hkui-focus-ring)] dark:border-[#f5dea5]/30 dark:bg-white/5"
			>
				<AppIcon name="info" size={14} />
			</button>

			<Dialog
				open={open}
				onClose={() => setOpen(false)}
				title="優惠券發放規則"
				description="建立前請確認以下規則，前端會先檢查，系統最終以後端為準。"
				size="lg"
			>
				<div className="flex flex-col gap-3">
					{RULES.map((rule, idx) => {
						const isOpen = expanded.has(idx);
						return (
							<div
								key={rule.q}
								className="glass-card overflow-hidden rounded-2xl"
							>
								<button
									type="button"
									aria-expanded={isOpen}
									onClick={() => toggle(idx)}
									className="flex w-full cursor-pointer items-center justify-between gap-4 border-0 bg-transparent px-5 py-4 text-left transition-colors duration-200 hover:bg-hk-surface-glass-hover"
								>
									<span className="text-base font-bold text-hk-heading">
										{rule.q}
									</span>
									<AppIcon
										name="chevron-down"
										className={`shrink-0 transition-transform duration-300 ease-in-out ${isOpen ? "rotate-180" : ""}`}
										size={28}
									/>
								</button>
								{isOpen && (
									<div className="px-5 pb-4 text-sm leading-relaxed text-hk-body">
										{rule.a}
									</div>
								)}
							</div>
						);
					})}
				</div>
			</Dialog>
		</>
	);
}
