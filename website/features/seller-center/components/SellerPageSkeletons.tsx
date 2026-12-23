import { useTranslations } from "next-intl";
import * as React from "react";
import "@/styles/components/seller-mobile-disclosure.css";
import { SellerTableSkeletonRows } from "./SellerSkeletons";

function useRowKeys(count: number, prefix: string): string[] {
	return React.useMemo(
		() => Array.from({ length: count }, (_, i) => `${prefix}-${i}`),
		[count, prefix],
	);
}

const bone = "seller-skeleton__bone";

type CellProps = {
	label?: string;
	align?: "left" | "center" | "right";
	className?: string;
};

function cellClass({ align, className }: CellProps) {
	return [
		align === "center" ? "is-center" : align === "right" ? "is-right" : "",
		className,
	]
		.filter(Boolean)
		.join(" ");
}

function CellCheck({ className }: CellProps) {
	return (
		<td className={className} data-label="選取">
			<span className={`${bone} seller-skeleton__check`} />
		</td>
	);
}

function CellBar({ label, align, className }: CellProps) {
	return (
		<td className={cellClass({ align })} data-label={label}>
			<span className={`${bone} seller-skeleton__line ${className ?? ""}`} />
		</td>
	);
}

function CellPriceStack() {
	return (
		<td data-label="價格">
			<div className="seller-products-table__price flex flex-col items-start">
				<span className={`${bone} seller-skeleton__line`} />
				<span
					className={`${bone} seller-skeleton__line seller-skeleton__line--short mt-1`}
				/>
			</div>
		</td>
	);
}

function CellPill({ label, align = "center" }: CellProps) {
	return (
		<td className={cellClass({ align })} data-label={label}>
			<span className={`${bone} seller-skeleton__pill`} />
		</td>
	);
}

function CellButton({
	label = "操作",
	align = "center",
	className,
}: CellProps) {
	return (
		<td className={cellClass({ align })} data-label={label}>
			<span className={`${bone} seller-skeleton__button ${className ?? ""}`} />
		</td>
	);
}

function CellAvatarStack({
	label,
	className = "seller-orders__buyer",
}: CellProps) {
	return (
		<td data-label={label}>
			<div className={className}>
				<span className={`${bone} seller-skeleton__avatar`} />
				<div className="min-w-0 flex-1">
					<span className={`${bone} seller-skeleton__line`} />
					<span
						className={`${bone} seller-skeleton__line seller-skeleton__line--short mt-1.5`}
					/>
				</div>
			</div>
		</td>
	);
}

function CellThumbBar({ product = false }: { product?: boolean }) {
	return (
		<td data-label="商品">
			<div
				className={
					product
						? "seller-products-table__product"
						: "seller-orders__product-cell"
				}
			>
				<span
					className={
						product
							? "seller-products-table__thumb"
							: "seller-orders__product-thumb"
					}
				>
					<span className={`${bone} block size-full`} />
				</span>
				<span className="min-w-0 flex-1">
					<span className={`${bone} seller-skeleton__line`} />
				</span>
			</div>
		</td>
	);
}

interface RowsProps {
	rows?: number;
}

export function SellerOrdersSkeletonRows({ rows = 6 }: RowsProps) {
	return (
		<>
			{useRowKeys(rows, "skel-order").map((key) => (
				<tr key={key} className="seller-skeleton__row">
					<CellCheck className="seller-orders__col-select" />
					<CellBar label="訂單編號" />
					<CellAvatarStack label="顧客資訊" />
					<CellThumbBar />
					<CellBar
						label="數量"
						align="center"
						className="seller-skeleton__line--short"
					/>
					<CellBar label="金額" align="right" />
					<CellBar label="配送方式" align="center" />
					<CellPill label="訂單狀態" />
					<CellButton />
				</tr>
			))}
		</>
	);
}

export function SellerRfqsSkeletonRows({ rows = 6 }: RowsProps) {
	const t = useTranslations("sellerRfqs.columns");
	return (
		<>
			{useRowKeys(rows, "skel-rfq").map((key) => (
				<tr key={key} className="seller-skeleton__row">
					<CellBar label={t("item")} />
					<CellBar label={t("quantity")} />
					<CellBar label={t("area")} />
					<CellBar label={t("deadline")} />
					<CellPill label={t("status")} />
					<CellButton />
				</tr>
			))}
		</>
	);
}

export function SellerProductsSkeletonRows({
	rows = 6,
	delegated = false,
	canPublish = true,
}: RowsProps & { delegated?: boolean; canPublish?: boolean }) {
	return (
		<>
			{useRowKeys(rows, "skel-product").map((key) => (
				<tr
					key={key}
					className="seller-skeleton__row seller-products-table__row"
				>
					{canPublish && <CellCheck className="seller-products-table__check" />}
					{delegated && <CellBar label="商品 ID" />}
					<CellThumbBar product />
					{!delegated && <CellBar label="評分" />}
					<CellBar label="分類" />
					<CellPriceStack />
					<CellBar label="庫存" className="seller-skeleton__line--short" />
					{!delegated && (
						<CellBar label="收藏" className="seller-skeleton__line--short" />
					)}
					<CellBar label="銷量" className="seller-skeleton__line--short" />
					{!delegated && <CellBar label="上架時間" />}
					<CellPill label="狀態" align="left" />
					<CellButton
						align="left"
						className="seller-skeleton__button--product"
					/>
				</tr>
			))}
		</>
	);
}

export function SellerInventorySkeletonRows({ rows = 6 }: RowsProps) {
	return (
		<>
			{useRowKeys(rows, "skel-inv").map((key) => (
				<tr key={key} className="seller-skeleton__row">
					<CellBar label="商品名稱" />
					<CellBar
						label="當前庫存"
						align="center"
						className="seller-skeleton__line--short"
					/>
					<CellBar label="建議安全庫存" align="center" />
					<CellBar label="週銷趨勢" align="center" />
					<CellBar label="預估售罄" align="center" />
					<CellPill label="狀態" />
					<CellBar label="庫存價值" align="right" />
					<CellButton />
				</tr>
			))}
		</>
	);
}

export function SellerCustomersSkeletonRows({ rows = 5 }: RowsProps) {
	return (
		<>
			{useRowKeys(rows, "skel-cust").map((key) => (
				<tr key={key} className="seller-skeleton__row">
					<CellAvatarStack label="客戶" className="seller-customers__name" />
					<CellBar label="標籤" />
					<CellBar
						label="訂單"
						align="center"
						className="seller-skeleton__line--short"
					/>
					<CellBar label="累計消費" align="right" />
					<CellBar label="最近購買" align="center" />
					<CellButton />
				</tr>
			))}
		</>
	);
}

interface PostsSkeletonProps {
	count?: number;
}

export function SellerPostsSkeleton({ count = 4 }: PostsSkeletonProps) {
	return (
		<ul
			className="seller-posts__list"
			aria-live="polite"
			aria-busy="true"
			aria-label="載入動態中"
		>
			{useRowKeys(count, "skel-post").map((key) => (
				<li key={key} className="seller-posts__row">
					<div className="seller-posts__cover">
						<span className={`${bone} block size-full`} />
					</div>
					<div className="seller-posts__main">
						<div className="seller-posts__excerpt seller-skeleton__excerpt">
							<span className={`${bone} seller-skeleton__line w-[90%]`} />
							<span className={`${bone} seller-skeleton__line w-[60%]`} />
						</div>
						<div className="seller-posts__stats">
							{[0, 1, 2, 3].map((i) => (
								<span key={i} className="seller-posts__stat">
									<span className={`${bone} seller-skeleton__line w-9`} />
								</span>
							))}
						</div>
					</div>
					<div className="seller-posts__actions">
						{[0, 1].map((i) => (
							<span key={i} className={`${bone} seller-skeleton__button`} />
						))}
					</div>
				</li>
			))}
		</ul>
	);
}

export function SellerMobileDisclosureSkeleton({
	count = 4,
}: {
	count?: number;
}) {
	return (
		<ul
			className="seller-mobile-disclosure-list"
			aria-live="polite"
			aria-busy="true"
			aria-label="載入中"
		>
			{useRowKeys(count, "skel-disclosure").map((key) => (
				<li key={key} className="seller-mobile-disclosure-list__item">
					<div className="seller-mobile-disclosure">
						<div className="seller-mobile-disclosure__summary cursor-default">
							<span className="seller-mobile-disclosure__leading">
								<span className={`${bone} block size-full`} />
							</span>
							<span className="seller-mobile-disclosure__title">
								<span className={`${bone} seller-skeleton__line w-full`} />
							</span>
							<span className="seller-mobile-disclosure__meta">
								<span className={`${bone} seller-skeleton__line w-6`} />
							</span>
							<span className="seller-mobile-disclosure__status">
								<span className={`${bone} seller-skeleton__line w-9`} />
							</span>
							<span className="seller-mobile-disclosure__chevron">
								<span className={`${bone} size-4`} />
							</span>
						</div>
					</div>
				</li>
			))}
		</ul>
	);
}

interface CouponsSkeletonProps {
	count?: number;
}

const shimmerBg =
	"bg-[linear-gradient(100deg,var(--hkui-default-200)_0%,var(--hkui-default-200)_35%,rgb(var(--color-neutral-cream-rgb)/0.72)_50%,var(--hkui-default-200)_65%,var(--hkui-default-200)_100%)] dark:bg-[linear-gradient(100deg,rgba(245,233,195,0.1)_0%,rgba(245,233,195,0.1)_35%,rgba(245,233,195,0.32)_50%,rgba(245,233,195,0.1)_65%,rgba(245,233,195,0.1)_100%)] bg-[length:220%_100%] bg-[position:100%_0] animate-sc-skel-shimmer motion-reduce:animate-none";

function getShimmerDelay(index: number): React.CSSProperties {
	const delay =
		index === 0
			? 0
			: index === 1
				? 0.12
				: index === 2
					? 0.24
					: index === 3
						? 0.36
						: 0.48;
	return { animationDelay: `${delay}s` };
}

function getEntranceDelay(index: number): React.CSSProperties {
	return { animationDelay: `${Math.min(index, 5) * 0.07}s` };
}

export function SellerCouponsSkeleton({ count = 4 }: CouponsSkeletonProps) {
	const keys = useRowKeys(count, "skel-coupon");
	return (
		<ul
			className="seller-coupons__list"
			aria-live="polite"
			aria-busy="true"
			aria-label="載入中"
		>
			{keys.map((key, idx) => (
				<li
					key={key}
					className="seller-coupons__item animate-sc-skel-in motion-reduce:animate-none"
					style={getEntranceDelay(idx)}
				>
					<div className="seller-coupons__chip">
						<span
							className={`${shimmerBg} block h-[22px] w-[68%] rounded-[var(--hkui-radius-sm)]`}
							style={getShimmerDelay(idx)}
						/>
						<span
							className={`${shimmerBg} block h-[11px] w-[40%] rounded-[var(--hkui-radius-sm)]`}
							style={getShimmerDelay(idx)}
						/>
					</div>
					<div className="seller-coupons__main">
						<span
							className={`${shimmerBg} block h-[14px] w-[82%] rounded-[var(--hkui-radius-sm)]`}
							style={getShimmerDelay(idx)}
						/>
						<span
							className={`${shimmerBg} block h-[11px] w-[56%] rounded-[var(--hkui-radius-sm)]`}
							style={getShimmerDelay(idx)}
						/>
						<span
							className={`${shimmerBg} block h-[11px] w-[38%] rounded-[var(--hkui-radius-sm)]`}
							style={getShimmerDelay(idx)}
						/>
					</div>
					<div className="seller-coupons__state">
						<span
							className={`${shimmerBg} block h-[22px] w-[56px] rounded-[var(--radius-pill)]`}
							style={getShimmerDelay(idx)}
						/>
					</div>
					<div className="seller-coupons__actions">
						<span
							className={`${shimmerBg} block h-8 w-[60px] rounded-[var(--hkui-radius-sm)]`}
							style={getShimmerDelay(idx)}
						/>
						<span
							className={`${shimmerBg} block h-8 w-[60px] rounded-[var(--hkui-radius-sm)]`}
							style={getShimmerDelay(idx)}
						/>
					</div>
				</li>
			))}
		</ul>
	);
}

export function SellerDashboardSkeleton() {
	return (
		<div
			className="flex flex-col gap-[var(--hkui-space-5)]"
			role="status"
			aria-busy="true"
			aria-label="載入中"
		>
			<div className="flex flex-col gap-[10px] p-[var(--hkui-space-5)] bg-[var(--hkui-content1)] border border-[var(--hkui-divider)] rounded-[var(--hkui-radius-lg)] min-h-[120px]">
				<span className="block h-[12px] w-[25%] bg-[var(--hkui-default-200)] rounded-[var(--hkui-radius-sm)] animate-pulse motion-reduce:animate-none motion-reduce:opacity-70 dark:bg-[rgba(245,233,195,0.12)]" />
				<span className="block h-[12px] w-[90%] bg-[var(--hkui-default-200)] rounded-[var(--hkui-radius-sm)] animate-pulse motion-reduce:animate-none motion-reduce:opacity-70 dark:bg-[rgba(245,233,195,0.12)]" />
				<span className="block h-[12px] w-[40%] bg-[var(--hkui-default-200)] rounded-[var(--hkui-radius-sm)] animate-pulse motion-reduce:animate-none motion-reduce:opacity-70 dark:bg-[rgba(245,233,195,0.12)]" />
			</div>
			<div className="seller-stats seller-summary-rail">
				{["a", "b", "c", "d"].map((k) => (
					<div
						key={k}
						className="flex flex-col gap-[10px] p-[var(--hkui-space-4)] bg-[var(--hkui-content1)] border border-[var(--hkui-divider)] rounded-[var(--hkui-radius-lg)]"
					>
						<span className="w-8 h-8 rounded-full shrink-0 block bg-[var(--hkui-default-200)] animate-pulse motion-reduce:animate-none motion-reduce:opacity-70 dark:bg-[rgba(245,233,195,0.12)]" />
						<span className="block h-[12px] w-[25%] bg-[var(--hkui-default-200)] rounded-[var(--hkui-radius-sm)] animate-pulse motion-reduce:animate-none motion-reduce:opacity-70 dark:bg-[rgba(245,233,195,0.12)]" />
						<span className="block h-[12px] w-[40%] bg-[var(--hkui-default-200)] rounded-[var(--hkui-radius-sm)] animate-pulse motion-reduce:animate-none motion-reduce:opacity-70 dark:bg-[rgba(245,233,195,0.12)]" />
					</div>
				))}
			</div>
			<div className="grid grid-cols-2 gap-[var(--hkui-space-4)] max-[800px]:grid-cols-1">
				{["todos", "shipping"].map((k) => (
					<div
						key={k}
						className="flex flex-col gap-3 p-[var(--hkui-space-5)] bg-[var(--hkui-content1)] border border-[var(--hkui-divider)] rounded-[var(--hkui-radius-lg)] min-h-[200px]"
					>
						<span className="block h-[12px] w-[40%] bg-[var(--hkui-default-200)] rounded-[var(--hkui-radius-sm)] animate-pulse motion-reduce:animate-none motion-reduce:opacity-70 dark:bg-[rgba(245,233,195,0.12)]" />
						{["a", "b", "c"].map((kk) => (
							<span
								key={`${k}-${kk}`}
								className="block h-[12px] w-[90%] bg-[var(--hkui-default-200)] rounded-[var(--hkui-radius-sm)] animate-pulse motion-reduce:animate-none motion-reduce:opacity-70 dark:bg-[rgba(245,233,195,0.12)]"
							/>
						))}
					</div>
				))}
			</div>
			<span className="visually-hidden">資料載入中</span>
		</div>
	);
}
