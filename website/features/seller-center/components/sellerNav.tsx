import type * as React from "react";
import SellerSidebarIcon from "@/components/shared/SellerSidebarIcon";

export type NavBadgeKey =
	| "orders"
	| "inventory"
	| "messages"
	| "notifications"
	| "posts"
	| "inquiries";

export type NavBadgeMap = Partial<Record<NavBadgeKey, number>>;

export type NavItem = {
	href: string;
	label: string;
	labelKey?:
		| "delegationActivity.navLabel"
		| "buyerRequests.navLabel"
		| "earnings.navLabel";
	icon: React.ReactNode;
	badge?: string | number;
	badgeKey?: NavBadgeKey;
	matchPrefix?: string;
};

export type NavGroup = {
	heading: string;
	items: NavItem[];
};

export const SELLER_NAV_GROUPS: NavGroup[] = [
	{
		heading: "營運",
		items: [
			{
				href: "/seller-center/dashboard",
				label: "總覽",
				icon: <SellerSidebarIcon name="chart" />,
			},
			{
				href: "/seller-center/notifications",
				label: "通知中心",
				icon: <SellerSidebarIcon name="notification" />,
				badgeKey: "notifications",
			},
			{
				href: "/seller-center/preview",
				label: "商店預覽",
				icon: <SellerSidebarIcon name="preview" />,
			},
			{
				href: "/seller-center/orders",
				label: "訂單管理",
				icon: <SellerSidebarIcon name="box" />,
				badgeKey: "orders",
			},
			{
				href: "/seller-center/rfqs",
				label: "Buyer requests",
				labelKey: "buyerRequests.navLabel",
				icon: <SellerSidebarIcon name="paper" />,
			},
			{
				href: "/seller-center/products",
				label: "商品管理",
				icon: <SellerSidebarIcon name="goods" />,
			},
			{
				href: "/seller-center/inventory",
				label: "庫存管理",
				icon: <SellerSidebarIcon name="stock" />,
				badgeKey: "inventory",
			},
		],
	},
	{
		heading: "行銷",
		items: [
			{
				href: "/seller-center/posts",
				label: "動態管理",
				icon: <SellerSidebarIcon name="edit" />,
				badgeKey: "posts",
			},
			{
				href: "/seller-center/coupons",
				label: "優惠券",
				icon: <SellerSidebarIcon name="ticket" />,
			},
			{
				href: "/seller-center/customers",
				label: "客戶管理",
				icon: <SellerSidebarIcon name="users" />,
			},
			{
				href: "/seller-center/messages",
				label: "訊息中心",
				icon: <SellerSidebarIcon name="chat" />,
				badgeKey: "messages",
			},
		],
	},
	{
		heading: "財務與設定",
		items: [
			{
				href: "/seller-center/earnings",
				label: "Earnings",
				labelKey: "earnings.navLabel",
				icon: <SellerSidebarIcon name="wallet" />,
			},
			{
				href: "/seller/measures",
				label: "措施與申覆",
				icon: <SellerSidebarIcon name="shield" />,
			},
			{
				href: "/seller/inquiries",
				label: "平台詢問",
				icon: <SellerSidebarIcon name="paper" />,
				badgeKey: "inquiries",
			},
			{
				href: "/seller-center/blocked-buyers",
				label: "封鎖名單",
				icon: <SellerSidebarIcon name="block" />,
			},
			{
				href: "/seller-center/delegation-activity",
				label: "Delegation activity",
				labelKey: "delegationActivity.navLabel",
				icon: <SellerSidebarIcon name="shield" />,
			},
		],
	},
];

export const SELLER_FOOTER_ITEMS: NavItem[] = [
	{
		href: "/seller-center/me",
		label: "商店設定",
		icon: <SellerSidebarIcon name="settings" />,
	},
];
