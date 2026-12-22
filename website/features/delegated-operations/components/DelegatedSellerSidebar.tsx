"use client";

import Link from "@/components/shared/Link";
import SellerAvatarImage from "@/components/shared/SellerAvatarImage";
import SellerSidebarIcon from "@/components/shared/SellerSidebarIcon";
import Button from "@/components/ui/Button";
import {
	type NavItem,
	SELLER_FOOTER_ITEMS,
	SELLER_NAV_GROUPS,
} from "@/features/seller-center/components/sellerNav";
import { usePathname } from "@/lib/intl/navigation";
import { delegatedHref, isDelegatedHiddenHref } from "../nav-policy";
import { useDelegatedSession } from "../state/DelegatedSessionContext";

export default function DelegatedSellerSidebar({
	storeId,
	onRequestEnd,
}: {
	storeId: string;
	onRequestEnd: () => void;
}) {
	const { summary, ending, sessionId } = useDelegatedSession();
	const pathname = usePathname() ?? "";
	const groups = SELLER_NAV_GROUPS.map((group) => ({
		heading: group.heading,
		items: group.items.filter((item) => !isDelegatedHiddenHref(item.href)),
	})).filter((group) => group.items.length > 0);
	const footerItems = SELLER_FOOTER_ITEMS.filter(
		(item) => !isDelegatedHiddenHref(item.href),
	);
	const allItems = [...groups.flatMap((group) => group.items), ...footerItems];

	return (
		<aside className="seller-sidebar" aria-hidden={false}>
			<div className="seller-sidebar__profile">
				<div className="seller-sidebar__avatar" aria-hidden="true">
					<SellerAvatarImage src={null} alt="" variant="identity" />
				</div>
				<div className="seller-sidebar__profile-meta">
					<strong title={summary?.target.storeName ?? undefined}>
						{summary?.target.storeName ?? ""}
					</strong>
					<small>賣家 ID：{storeId}</small>
				</div>
			</div>

			<nav className="seller-sidebar__nav" aria-label="代行工作區導覽">
				{groups.map((group) => (
					<div key={group.heading} className="seller-sidebar__group">
						<div className="seller-sidebar__heading">{group.heading}</div>
						{group.items.map((item) => (
							<DelegatedNavLink
								key={item.href}
								item={item}
								sessionId={sessionId}
								pathname={pathname}
								allItems={allItems}
							/>
						))}
					</div>
				))}
			</nav>

			<div className="seller-sidebar__footer">
				{footerItems.map((item) => (
					<DelegatedNavLink
						key={item.href}
						item={item}
						sessionId={sessionId}
						pathname={pathname}
						allItems={allItems}
					/>
				))}

				<Button
					type="button"
					variant="light"
					color="danger"
					className="seller-sidebar__item seller-sidebar__item--signout h-auto justify-start"
					disabled={ending}
					onClick={onRequestEnd}
				>
					<span className="seller-sidebar__icon" aria-hidden="true">
						<SellerSidebarIcon name="logout" />
					</span>
					<span className="seller-sidebar__label">結束代行</span>
				</Button>
			</div>
		</aside>
	);
}

function DelegatedNavLink({
	item,
	sessionId,
	pathname,
	allItems,
}: {
	item: NavItem;
	sessionId: string;
	pathname: string;
	allItems: NavItem[];
}) {
	const href = delegatedHref(item.href, sessionId);
	const isActive = isActiveDelegatedItem(item, sessionId, pathname, allItems);
	return (
		<Link
			href={href}
			className={
				isActive
					? "seller-sidebar__item seller-sidebar__item--active"
					: "seller-sidebar__item"
			}
			aria-current={isActive ? "page" : undefined}
		>
			<span className="seller-sidebar__icon" aria-hidden="true">
				{item.icon}
			</span>
			<span className="seller-sidebar__label">{item.label}</span>
		</Link>
	);
}

function isActiveDelegatedItem(
	item: NavItem,
	sessionId: string,
	pathname: string,
	allItems: NavItem[],
): boolean {
	const target = delegatedHref(item.href, sessionId);
	if (!matches(target, pathname)) return false;
	return !allItems.some((other) => {
		if (other === item) return false;
		const otherTarget = delegatedHref(other.href, sessionId);
		return matches(otherTarget, pathname) && otherTarget.length > target.length;
	});
}

function matches(target: string, pathname: string): boolean {
	return pathname === target || pathname.startsWith(`${target}/`);
}
