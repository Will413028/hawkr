"use client";

import {
	OrderLineReviewState,
	OrderStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { useTranslations } from "next-intl";
import AppImage from "@/components/shared/AppImage";
import Link from "@/components/shared/Link";
import Button from "@/components/ui/Button";
import { AccountEmptyStateIcon } from "@/features/account/components/AccountEmptyIcon";
import { actionErrorText } from "@/lib/connect/error-text";
import { useBuyerOrderList } from "@/lib/hooks/useBuyerOrders";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { imageUri } from "@/lib/media/image";
import { storeCardView } from "@/lib/seller/storeCardView";
import { useStoreCardText } from "@/lib/seller/useStoreCardViews";

const COMPLETED = [OrderStatus.COMPLETED];

export default function PendingReviewsList() {
	const t = useTranslations("buyerOrders.reviews");
	const tCommon = useTranslations("common");
	const defaultErrors = useDefaultErrorText();
	const storeText = useStoreCardText();
	const list = useBuyerOrderList(COMPLETED);
	const todo = list.orders.flatMap((order) => {
		const lines = order.lines.filter(
			(line) => line.reviewState === OrderLineReviewState.REVIEWABLE,
		);
		return lines.length > 0 ? [{ order, lines }] : [];
	});

	if (list.loading && list.orders.length === 0) {
		return <p className="text-foreground-soft text-sm">{t("loading")}</p>;
	}

	const error = list.error ? (
		<div className="flex flex-wrap items-center justify-center gap-3">
			<p className="m-0 text-sm text-danger-700" role="alert">
				{actionErrorText(list.error, defaultErrors)}
			</p>
			<Button
				size="sm"
				variant="bordered"
				color="default"
				onClick={() => void list.retry()}
			>
				{tCommon("retry")}
			</Button>
		</div>
	) : null;
	const more = list.hasMore ? (
		<div className="flex justify-center">
			<Button
				variant="bordered"
				color="default"
				onClick={() => void list.loadMore()}
				disabled={list.loadingMore}
				isLoading={list.loadingMore}
				loadingLabel={t("loadingMore")}
			>
				{t("loadMore")}
			</Button>
		</div>
	) : null;

	if (todo.length === 0) {
		if (error) return error;
		if (more) return more;
		return (
			<div className="flex flex-col items-center justify-center gap-3 py-8 px-5 text-center text-foreground-soft">
				<AccountEmptyStateIcon variant="reviews" />
				<p className="text-base font-extrabold text-foreground m-0">
					{t("emptyTitle")}
				</p>
				<p className="max-w-[32ch] text-[0.8125rem] leading-[1.6] m-0">
					{t("emptyHint")}
				</p>
				<Button href="/account/orders" variant="bordered" color="default">
					{t("allOrders")}
				</Button>
			</div>
		);
	}

	return (
		<div className="flex flex-col gap-3">
			{error}
			<ul className="list-none m-0 p-0 flex flex-col gap-3">
				{todo.map(({ order, lines }) => {
					const cover = imageUri(lines[0].image, "thumb") ?? "";
					const itemCount = lines.reduce((sum, it) => sum + it.quantity, 0);
					return (
						<li
							key={order.orderNo}
							className="bg-content1 border border-divider rounded-hkui-lg transition-colors duration-200 hover:border-hkui-primary-200"
						>
							<Link
								href={`/account/orders/${order.orderNo}/review`}
								className="flex flex-col gap-3 p-4 text-inherit no-underline"
							>
								<div className="flex justify-between items-center">
									<strong className="text-base font-semibold">
										{storeCardView(order.store, storeText)?.name}
									</strong>
									<span className="text-xs font-semibold px-2.5 py-1 rounded-full bg-success-50 text-success-700">
										{t("badge")}
									</span>
								</div>
								<div className="grid grid-cols-[64px_1fr_auto] gap-3 items-center">
									{cover ? (
										<AppImage
											src={cover}
											width={64}
											height={64}
											sizes="64px"
											alt={lines[0].productTitle}
											className="w-16 h-16 rounded-hkui-md object-cover bg-default-100"
											loading="eager"
										/>
									) : (
										<span
											className="w-16 h-16 rounded-hkui-md bg-default-100"
											aria-hidden="true"
										/>
									)}
									<div className="flex flex-col gap-[2px] text-sm text-hk-body">
										{lines.slice(0, 2).map((it) => (
											<span key={it.id}>
												{it.productTitle}
												<small className="text-foreground-soft">
													{" "}
													× {it.quantity}
												</small>
											</span>
										))}
										{lines.length > 2 ? (
											<small className="text-foreground-soft">
												{t("moreLines", { count: lines.length })}
											</small>
										) : null}
									</div>
									<div className="text-right flex flex-col">
										<small className="text-xs text-foreground-soft">
											{t("itemCount", { count: itemCount })}
										</small>
										<strong className="text-base text-hk-primary font-bold">
											{t("write")}
										</strong>
									</div>
								</div>
							</Link>
						</li>
					);
				})}
			</ul>
			{more}
		</div>
	);
}
