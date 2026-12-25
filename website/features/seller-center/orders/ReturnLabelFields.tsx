"use client";

import { fieldMessage } from "@hawkr/api/connect/submit";
import { orderingReturnRequestRefundWithoutReturnAction } from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import * as React from "react";
import { ImageUploader } from "@/components/ui/ImageUploader";
import {
	CarrierFields,
	type CarrierValue,
} from "@/features/after-sales/components/CarrierFields";
import {
	type StagedLabel,
	uploadReturnLabel,
} from "@/features/after-sales/evidenceUpload";
import { actionErrorText } from "@/lib/connect/error-text";
import { useDefaultErrorText, useUiText } from "@/lib/i18n/ui-text";

const LABEL_ACCEPT =
	"image/jpeg,image/png,image/webp,image/gif,application/pdf";

export function ReturnLabelFields({
	file,
	onFileChange,
	shipment,
	onShipmentChange,
	uploading,
	onUploadingChange,
	checked,
	fields,
}: {
	file: StagedLabel | null;
	onFileChange: (next: StagedLabel | null) => void;
	shipment: CarrierValue;
	onShipmentChange: (next: CarrierValue) => void;
	uploading: boolean;
	onUploadingChange: (uploading: boolean) => void;
	checked: boolean;
	fields: Parameters<typeof fieldMessage>[0];
}) {
	const defaults = useDefaultErrorText();
	const t = useTranslations("afterSales");
	const tPhoto = useTranslations("photoUploader");
	const ut = useUiText();
	const [progress, setProgress] = React.useState(0);
	const [uploadError, setUploadError] = React.useState("");
	const error =
		uploadError ||
		(checked && !file
			? t("returnLabelRequired")
			: fieldMessage(fields, "return_label.staged_token") ||
				fieldMessage(fields, "return_label"));

	const pick = async (picked: File) => {
		onUploadingChange(true);
		setProgress(0);
		setUploadError("");
		try {
			onFileChange(await uploadReturnLabel(picked, setProgress));
		} catch (e) {
			setUploadError(actionErrorText(e, defaults));
		} finally {
			onUploadingChange(false);
		}
	};

	return (
		<>
			<h3 className="m-0 text-sm font-semibold">{t("returnLabel")}</h3>
			<p className="m-0 text-sm text-hk-muted">
				{t("returnLabelHint", {
					action: ut(orderingReturnRequestRefundWithoutReturnAction()),
				})}
			</p>
			<ImageUploader
				size="sm"
				label={t("uploadReturnLabel")}
				accept={LABEL_ACCEPT}
				value={file?.previewUrl ?? null}
				valueKind={file?.kind}
				onPick={(picked) => void pick(picked)}
				onClear={() => onFileChange(null)}
				uploading={uploading}
				progress={progress}
				error={error}
			/>
			<CarrierFields
				value={shipment}
				onChange={onShipmentChange}
				checked={checked}
				fields={fields}
				pathPrefix="return_label."
			/>
		</>
	);
}
