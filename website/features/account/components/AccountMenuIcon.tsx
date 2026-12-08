import AppIcon, { type AppIconName } from "@/components/shared/AppIcon";

export type AccountMenuIconName =
	| "overview"
	| "orders"
	| "coupons"
	| "wallet"
	| "favorites"
	| "recent"
	| "reviews"
	| "notifications"
	| "profile"
	| "addresses"
	| "invoiceProfiles"
	| "findSellers"
	| "reports"
	| "blocked";

interface AccountMenuIconProps {
	name: AccountMenuIconName;
	className?: string;
}

const ACCOUNT_MENU_ICONS: Record<AccountMenuIconName, AppIconName> = {
	overview: "category",
	orders: "bag",
	coupons: "ticket",
	wallet: "wallet",
	favorites: "heart",
	recent: "clock",
	reviews: "star",
	notifications: "notification",
	profile: "user",
	addresses: "location",
	invoiceProfiles: "document",
	findSellers: "sparkle",
	reports: "flag",
	blocked: "block",
};

export default function AccountMenuIcon({
	name,
	className,
}: AccountMenuIconProps) {
	return (
		<AppIcon name={ACCOUNT_MENU_ICONS[name]} size={24} className={className} />
	);
}
