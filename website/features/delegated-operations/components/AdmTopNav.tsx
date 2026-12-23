"use client";

import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import BrandLogo from "@/components/shared/BrandLogo";
import Link from "@/components/shared/Link";
import ThemeToggle from "@/components/shared/ThemeToggle";
import { usePathname } from "@/lib/intl/navigation";
import { useDelegatedSession } from "../state/DelegatedSessionContext";

const TOP_NAV_ITEMS = [
	{ segment: "dashboard", label: "賣家總覽" },
	{ segment: "products", label: "商品管理" },
	{ segment: "orders", label: "訂單管理" },
	{ segment: "customers", label: "客戶管理" },
	{ segment: "posts", label: "動態" },
	{ segment: "analytics", label: "數據分析" },
];

export default function AdmTopNav() {
	const pathname = usePathname() ?? "";
	const { hasCapability, sessionId } = useDelegatedSession();
	const base = `/adm/${encodeURIComponent(sessionId)}`;

	return (
		<header className="adm-topnav">
			<BrandLogo variant="horizontal" size="xs" />

			<nav className="adm-topnav__nav" aria-label="賣家工作區導覽">
				{TOP_NAV_ITEMS.map((item) => {
					const href = `${base}/${item.segment}`;
					const active = pathname === href || pathname.startsWith(`${href}/`);
					return (
						<Link
							key={item.segment}
							href={href}
							className={
								active
									? "adm-topnav__item adm-topnav__item--active"
									: "adm-topnav__item"
							}
							aria-current={active ? "page" : undefined}
						>
							{item.label}
						</Link>
					);
				})}
			</nav>

			<div className="adm-topnav__actions">
				{hasCapability(Capability.PRODUCTS_WRITE) ? (
					<Link
						href={`${base}/products/new`}
						data-hkui-button=""
						className="adm-topnav__cta"
					>
						＋ 上架新商品
					</Link>
				) : null}
				<ThemeToggle />
			</div>
		</header>
	);
}
