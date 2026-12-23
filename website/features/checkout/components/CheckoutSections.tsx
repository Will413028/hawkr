"use client";

import { useTranslations } from "next-intl";
import type * as React from "react";
import AppImage from "@/components/shared/AppImage";
import Avatar from "@/components/shared/Avatar";
import { BackLink } from "@/components/shared/BackLink";
import Link from "@/components/shared/Link";
import Button from "@/components/ui/Button";
import { imageUri } from "@/lib/media/image";

export function CheckoutFrame({ children }: { children: React.ReactNode }) {
	const t = useTranslations("checkout");
	return (
		<section className="max-w-[1100px] mx-auto py-10 px-4 pb-16 max-md:pb-28">
			<header className="mb-10">
				<BackLink
					fallbackHref="/cart"
					className="inline-flex text-xs font-bold text-foreground-soft no-underline mb-4"
				>
					{t("back")}
				</BackLink>
				<p className="text-[0.6875rem] font-black text-hk-accent tracking-[0.12em] m-0 mb-1">
					CHECKOUT
				</p>
				<h1>{t("title")}</h1>
			</header>
			<div className="grid grid-cols-1 lg:grid-cols-[1fr_380px] gap-8 items-start">
				{children}
			</div>
		</section>
	);
}

export function CheckoutNotice({
	message,
	link = true,
	busy = false,
	children,
}: {
	message: string;
	link?: boolean;
	busy?: boolean;
	children?: React.ReactNode;
}) {
	const t = useTranslations("checkout");
	return (
		<section
			className="min-h-[calc(100vh-280px)] flex flex-col items-center justify-center gap-4 text-center px-4"
			aria-busy={busy || undefined}
		>
			<h1 className="sr-only">{t("title")}</h1>
			<p>{message}</p>
			{link && (
				<Link
					href="/cart"
					className="hk-cta-primary inline-flex items-center justify-center min-h-[48px] px-[22px] rounded-[var(--radius-pill)] border border-hk-primary bg-hk-primary text-hk-inverse font-bold no-underline transition-all duration-200 ease-in-out hover:-translate-y-0.5 hover:shadow-hk-card"
				>
					{t("backToCart")}
				</Link>
			)}
			{children}
		</section>
	);
}

export function CheckoutSection({
	index,
	title,
	children,
}: {
	index: number;
	title: string;
	children: React.ReactNode;
}) {
	return (
		<section className="bg-content1 border border-divider rounded-[32px] p-[18px] shadow-hk-card">
			<div className="mb-5">
				<h2 className="text-lg font-extrabold text-foreground m-0 flex items-center gap-3">
					<span className="w-6 h-6 rounded-full bg-hk-primary text-hk-inverse inline-flex items-center justify-center text-xs font-black">
						{index}
					</span>
					{title}
				</h2>
			</div>
			{children}
		</section>
	);
}

export function SellerLogo({ src }: { src?: string }) {
	return (
		<span
			className="w-8 h-8 rounded-full border border-divider bg-content2 inline-flex items-center justify-center overflow-hidden shrink-0 text-xs font-bold text-hk-accent"
			aria-hidden="true"
		>
			<Avatar
				src={src}
				alt=""
				entity="seller"
				className="w-full h-full object-cover"
				loading="eager"
				fallback="empty"
			/>
		</span>
	);
}

export function ProductThumb({
	image,
	alt,
}: {
	image: Parameters<typeof imageUri>[0];
	alt: string;
}) {
	return (
		<span className="w-[56px] h-[56px] rounded-hkui-md border border-divider bg-content2 inline-flex items-center justify-center overflow-hidden shrink-0">
			<AppImage
				src={imageUri(image, "thumb") ?? ""}
				alt={alt}
				width={56}
				height={56}
				sizes="56px"
				loading="eager"
				className="w-full h-full object-cover"
			/>
		</span>
	);
}

export function LockedCard({
	label,
	value,
	detail,
	children,
}: {
	label: string;
	value: string;
	detail?: string;
	children?: React.ReactNode;
}) {
	return (
		<div className="flex items-center gap-3 p-[12px_14px] bg-content2 border border-divider rounded-hkui-lg">
			<div className="flex-1 min-w-0 flex flex-col gap-[2px]">
				<span className="text-[0.625rem] font-extrabold text-hk-accent tracking-[0.05em]">
					{label}
				</span>
				<strong className="text-xs font-extrabold text-foreground block">
					{value}
				</strong>
				{detail ? (
					<p className="m-0 text-[0.625rem] font-bold text-foreground-soft">
						{detail}
					</p>
				) : null}
			</div>
			{children}
		</div>
	);
}

export function SummaryCard({ children }: { children: React.ReactNode }) {
	const t = useTranslations("checkout");
	return (
		<aside className="bg-content1 border border-divider rounded-[32px] p-6 shadow-hk-card flex flex-col gap-5">
			<div className="flex flex-col">
				<p className="text-[0.625rem] font-black text-hk-accent tracking-[0.14em] m-0 mb-1">
					ORDER SUMMARY
				</p>
				<h2 className="text-lg font-extrabold text-foreground m-0">
					{t("summaryTitle")}
				</h2>
			</div>
			{children}
		</aside>
	);
}

export function SummaryRow({
	label,
	value,
	total = false,
}: {
	label: string;
	value: string;
	total?: boolean;
}) {
	return (
		<div className="flex justify-between items-center">
			<dt
				className={
					total
						? "text-sm font-extrabold text-foreground"
						: "text-xs font-bold text-foreground-soft"
				}
			>
				{label}
			</dt>
			<dd
				className={
					total
						? "m-0 text-xl font-black text-hk-accent"
						: "m-0 text-sm font-extrabold text-foreground"
				}
			>
				{value}
			</dd>
		</div>
	);
}

export function ErrorNotice({
	message,
	children,
}: {
	message: string;
	children?: React.ReactNode;
}) {
	return (
		<div
			className="p-3 rounded-hkui-md flex flex-col gap-2 border bg-danger-50 border-danger-100"
			role="alert"
		>
			<p className="hkui-login__hint hkui-login__hint--error">{message}</p>
			{children}
		</div>
	);
}

export function UnfinishedPayment({
	orderNo,
	message,
}: {
	orderNo: string;
	message: string | undefined;
}) {
	const t = useTranslations("checkout");
	return (
		<ErrorNotice message={t("unfinished")}>
			{message ? (
				<p className="m-0 text-xs text-foreground-soft">{message}</p>
			) : null}
			<Button href={`/orders/${encodeURIComponent(orderNo)}`} size="sm">
				{t("payAgain")}
			</Button>
		</ErrorNotice>
	);
}

export function Agreement() {
	const t = useTranslations("checkout");
	return (
		<p className="text-[0.625rem] font-bold text-foreground-soft text-center leading-normal m-0 [&_a]:text-hk-accent [&_a]:underline">
			{t.rich("agreement", {
				terms: (chunks) => <Link href="/terms">{chunks}</Link>,
				returns: (chunks) => <Link href="/return-policy">{chunks}</Link>,
			})}
		</p>
	);
}
