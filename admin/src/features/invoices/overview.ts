import type { MaterialSymbolName } from "@hawkr/icons/material-symbol";
import type { StatCardVariant } from "@/components/UI/StatCard";

export interface KpiMeta {
	label: string;
	icon: MaterialSymbolName;
	variant: StatCardVariant;

	href?: string;

	note?: string;
}

export const KPI_META: Record<string, KpiMeta> = {
	pending_tax_reviews: {
		label: "待審稅務身分",
		icon: "account_balance",
		variant: "warning",
		href: "/admin/invoices/tax-reviews",
	},
	near_deadline: {
		label: "即將到期的審核",
		icon: "timer",
		variant: "warning",
		href: "/admin/invoices/tax-reviews?filter=NEAR_DEADLINE",
	},
	provider_errors: {
		label: "AMEGO 串接異常",
		icon: "electrical_services",
		variant: "danger",
		href: "/admin/invoices/provider-accounts",
	},
	pending_jobs: {
		label: "待處理發票工作",
		icon: "list_alt",
		variant: "default",
		href: "/admin/invoices/jobs",
	},
	needs_manual: {
		label: "需人工處理",
		icon: "person_search",
		variant: "danger",
		href: "/admin/invoices/jobs?tab=NEEDS_MANUAL",
	},
	open_complaints: {
		label: "未結案發票申訴",
		icon: "support_agent",
		variant: "warning",
		href: "/admin/invoices/complaints",
	},
	overdue_complaints: {
		label: "逾期申訴",
		icon: "crisis_alert",
		variant: "danger",
		href: "/admin/invoices/complaints?tab=OVERDUE",
	},
	suspended_sellers: {
		label: "因發票違規停權",
		icon: "block",
		variant: "danger",
		href: "/admin/merchants?filter=suspended",
		note: "點擊後看到的是全部停權中的賣家；個別賣家的措施請到商家詳情的「措施歷史」查看。",
	},
};

export const KPI_ORDER = Object.keys(KPI_META);

export function kpiMetaOf(key: string): KpiMeta {
	return (
		KPI_META[key] ?? {
			label: key,
			icon: "help",
			variant: "default",
		}
	);
}

export function kpiDisplayValue(value: string, loading: boolean): string {
	if (loading) return "--";
	return value === "" ? "取不到" : value;
}
