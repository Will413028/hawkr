"use client";

import * as React from "react";
import BrandLogoLoader from "@/components/shared/BrandLogoLoader";
import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";

const WATCHDOG_MS = 15000;

export default function AuthGateWaitModal({ open }: { open: boolean }) {
	const [stalled, setStalled] = React.useState(false);

	React.useEffect(() => {
		if (!open) {
			setStalled(false);
			return;
		}
		const timer = window.setTimeout(() => setStalled(true), WATCHDOG_MS);
		return () => window.clearTimeout(timer);
	}, [open]);

	return (
		<Dialog
			open={open}
			onClose={() => {}}
			isDismissable={false}
			showCloseButton={false}
			autoFocus={false}
			size="sm"
			aria-busy={!stalled}
			className="w-[min(232px,100%)] border-[color:var(--color-neutral-panel)] bg-[linear-gradient(180deg,var(--hkui-content1),var(--hkui-content2))] text-hk-body shadow-[0_28px_70px_rgb(15_33_15_/_0.24),0_1px_0_rgb(255_255_255_/_0.8)_inset]"
			bodyClassName="flex flex-col items-center gap-3 px-6 py-6"
		>
			<div className="h-16 w-full">
				<BrandLogoLoader size="fit" />
			</div>

			<div
				className="grid justify-items-center gap-1"
				role="status"
				aria-live="polite"
			>
				<p className="m-0 text-sm font-semibold text-hk-heading">
					確認登入狀態中
				</p>
				<p className="m-0 text-xs text-hk-muted">
					{stalled ? "花的時間比預期久，可以重新整理再試" : "馬上就好，請稍候"}
				</p>
			</div>
			{stalled ? (
				<Button
					variant="bordered"
					size="sm"
					onClick={() => window.location.reload()}
				>
					重新整理
				</Button>
			) : null}
		</Dialog>
	);
}
