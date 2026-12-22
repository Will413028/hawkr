"use client";

import { useTranslations } from "next-intl";
import Button from "@/components/ui/Button";
import { Dialog } from "@/components/ui/Dialog";
import { actionErrorText } from "@/lib/connect/error-text";
import { useConfirmReceipt } from "@/lib/hooks/useBuyerOrders";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";

export default function ConfirmReceiptDialog({
	orderNo,
	open,
	onClose,
}: {
	orderNo: string;
	open: boolean;
	onClose: () => void;
}) {
	const t = useTranslations("buyerOrders.confirmReceipt");
	const defaultErrors = useDefaultErrorText();
	const confirm = useConfirmReceipt();
	const close = () => {
		confirm.reset();
		onClose();
	};

	return (
		<Dialog
			open={open}
			onClose={close}
			isDismissable={!confirm.isPending}
			title={t("title")}
			footer={
				<>
					<Button
						variant="bordered"
						color="default"
						disabled={confirm.isPending}
						onClick={close}
					>
						{t("cancel")}
					</Button>
					<Button
						disabled={confirm.isPending}
						isLoading={confirm.isPending}
						loadingLabel={t("pending")}
						onClick={() => confirm.mutate(orderNo, { onSuccess: close })}
					>
						{t("submit")}
					</Button>
				</>
			}
		>
			<p className="m-0 text-sm leading-relaxed">{t("body")}</p>
			{confirm.error ? (
				<p
					className="m-0 mt-3 text-sm font-semibold text-danger-700"
					role="alert"
				>
					{actionErrorText(confirm.error, defaultErrors)}
				</p>
			) : null}
		</Dialog>
	);
}
