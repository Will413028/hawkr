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
	| "findSellers"
	| "reports"
	| "enforcements"
	| "blocked"
	| "sellerCenter";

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
	findSellers: "sparkle",
	reports: "flag",
	enforcements: "shield",
	blocked: "block",
	sellerCenter: "storefront",
};

export default function AccountMenuIcon({
	name,
	className,
}: AccountMenuIconProps) {
	return (
		<AppIcon name={ACCOUNT_MENU_ICONS[name]} size={24} className={className} />
	);
}
