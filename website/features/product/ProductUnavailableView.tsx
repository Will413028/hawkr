"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import { useTranslations } from "next-intl";
import * as React from "react";
import EmptyStatePanel from "@/components/shared/EmptyStatePanel";
import Button from "@/components/ui/Button";
import { actionErrorText } from "@/lib/connect/error-text";
import { removeFavorite } from "@/lib/favorites/repo";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";

interface Props {
	productId: string;
}

export default function ProductUnavailableView({ productId }: Props) {
	const defaults = useDefaultErrorText();
	const te = useTranslations("errors.discovery");
	const [fromRecent, setFromRecent] = React.useState(false);
	React.useEffect(() => {
		if (typeof window === "undefined") return;
		const from = new URLSearchParams(window.location.search).get("from");
		if (from === "recent") setFromRecent(true);
	}, []);

	const [status, setStatus] = React.useState<
		"idle" | "removing" | "removed" | "error"
	>("idle");
	const [errorMsg, setErrorMsg] = React.useState<string | null>(null);

	const handleRemove = async () => {
		setStatus("removing");
		setErrorMsg(null);
		try {
			await removeFavorite(productId);
			setStatus("removed");
		} catch (e) {
			if (e instanceof ConnectError && e.code === Code.NotFound) {
				setStatus("removed");
				return;
			}
			setErrorMsg(actionErrorText(e, defaults));
			setStatus("error");
		}
	};

	return (
		<div
			className="min-h-[60vh] grid place-items-center p-[var(--hkui-space-6)]"
			data-hk-page-content-ready="product-detail"
			data-hk-product-detail-id={productId}
		>
			<div className="max-w-[480px] w-full flex flex-col items-center text-center gap-[var(--hkui-space-3)]">
				<EmptyStatePanel
					icon="box"
					title={te("productDelisted")}
					description={
						fromRecent ? te("delistedFromRecent") : te("delistedFromFavorite")
					}
					iconSize={128}
					className="!bg-transparent !border-0"
				/>
				{!fromRecent && status === "removed" ? (
					<p className="text-[length:var(--hkui-text-small)] text-[var(--hkui-foreground-soft)]">
						已從收藏移除。
					</p>
				) : status === "error" && errorMsg ? (
					<p
						role="alert"
						className="text-[length:var(--hkui-text-small)] text-[var(--hkui-danger)]"
					>
						{errorMsg}
					</p>
				) : null}
				<div className="flex flex-wrap gap-[var(--hkui-space-2)] justify-center">
					{fromRecent ? (
						<Button href="/account/recent" variant="bordered" color="default">
							回瀏覽紀錄
						</Button>
					) : (
						<>
							{status !== "removed" && (
								<Button
									variant="bordered"
									color="default"
									onClick={() => void handleRemove()}
									disabled={status === "removing"}
									isLoading={status === "removing"}
									loadingLabel="移除收藏中…"
								>
									移除這筆收藏
								</Button>
							)}
							<Button
								href="/account/favorites"
								variant="bordered"
								color="default"
							>
								回我的收藏
							</Button>
						</>
					)}
					<Button href="/market/products">去逛逛商品</Button>
				</div>
			</div>
		</div>
	);
}
