"use client";

import {
	type OrderLine,
	OrderSource,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { commonUnit, commonUnknown } from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import AppImage from "@/components/shared/AppImage";
import Link from "@/components/shared/Link";
import { optionalText, useUiText } from "@/lib/i18n/ui-text";
import { imageUri } from "@/lib/media/image";
import { formatOrderMoney } from "./orderPresentation";

export default function OrderLineList({
	lines,
	source,
	linkProducts = true,
}: {
	lines: readonly OrderLine[];
	source: OrderSource;
	linkProducts?: boolean;
}) {
	const t = useTranslations("orders.lines");
	const ut = useUiText();
	const quote = source === OrderSource.QUOTE;

	return (
		<ul className="list-none m-0 p-0 flex flex-col gap-3">
			{lines.map((line) => {
				const image = quote ? "" : (imageUri(line.image, "thumb") ?? "");
				const href =
					linkProducts && !quote && line.productId
						? `/products/${encodeURIComponent(line.productId)}`
						: "";
				const quantity =
					line.unit === undefined
						? `× ${line.quantity}`
						: t("quantityWithUnit", {
								quantity: line.quantity,
								unit:
									optionalText(ut, commonUnit(line.unit)) ??
									ut(commonUnknown()),
							});
				return (
					<li key={line.id} className="flex gap-3 items-center">
						{image ? (
							<AppImage
								src={image}
								alt={line.productTitle}
								width={64}
								height={64}
								sizes="64px"
								loading="eager"
								className="w-16 h-16 shrink-0 rounded-hkui-md object-cover bg-default-100"
							/>
						) : quote ? null : (
							<span
								className="w-16 h-16 shrink-0 rounded-hkui-md bg-default-100"
								aria-hidden="true"
							/>
						)}
						<div className="flex min-w-0 flex-1 flex-col gap-[2px]">
							{href ? (
								<Link
									href={href}
									className="text-base font-bold text-inherit no-underline hover:text-hk-primary"
								>
									{line.productTitle}
								</Link>
							) : (
								<strong className="text-base">{line.productTitle}</strong>
							)}
							{line.skuName ? (
								<small className="text-sm text-foreground-muted">
									{line.skuName}
								</small>
							) : null}
							<span className="text-sm text-foreground-muted">
								{line.unitPrice ? `${formatOrderMoney(line.unitPrice)} ` : ""}
								{quantity}
							</span>
						</div>
						<b className="text-base text-hk-primary">
							{formatOrderMoney(line.lineTotal)}
						</b>
					</li>
				);
			})}
		</ul>
	);
}
