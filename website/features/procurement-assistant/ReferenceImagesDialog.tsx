"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import { Button, Dialog } from "@/components/ui";
import type { ProcurementError } from "./errors";
import ReferenceImagesField from "./ReferenceImagesField";
import {
	type AttachedImage,
	referenceImagesToProto,
	withoutRemovedImages,
} from "./reference-images";

export interface ReferenceImagesSave {
	images: AttachedImage[];
	expectedRevisionId: string;
	clientRequestId: string;
}

export type ReferenceImagesSaveResult = true | ProcurementError | undefined;

interface Props {
	revisionId: string;
	saved: AttachedImage[];
	disabled: boolean;
	onSave: (command: ReferenceImagesSave) => Promise<ReferenceImagesSaveResult>;
	onClose: () => void;
}

const OUTCOME_UNKNOWN: readonly string[] = [
	"NETWORK_ERROR",
	"SERVER_ERROR",
	"INVALID_RESPONSE",
	"TURN_RESULT_INVALID",
	"UNKNOWN_ERROR",
];

const fingerprintOf = (images: AttachedImage[]) =>
	JSON.stringify(referenceImagesToProto(images));

export default function ReferenceImagesDialog({
	revisionId,
	saved,
	disabled,
	onSave,
	onClose,
}: Props) {
	const t = useTranslations("procurementAssistant");
	const [opened] = React.useState(() => ({
		revisionId,
		images: withoutRemovedImages(saved),
	}));
	const [images, setImages] = React.useState(opened.images);
	const [uploading, setUploading] = React.useState(false);
	const [sending, setSending] = React.useState(false);
	const [failure, setFailure] = React.useState<string | null>(null);
	const [unconfirmed, setUnconfirmed] = React.useState(false);
	const attemptRef = React.useRef<{
		fingerprint: string;
		clientRequestId: string;
	} | null>(null);
	const sendingRef = React.useRef(false);
	const busy = uploading || sending;
	const fingerprint = fingerprintOf(images);
	const unchanged = fingerprint === fingerprintOf(opened.images);

	const save = async () => {
		if (sendingRef.current || busy || unchanged || disabled) return;
		if (attemptRef.current?.fingerprint !== fingerprint)
			attemptRef.current = {
				fingerprint,
				clientRequestId: crypto.randomUUID(),
			};
		sendingRef.current = true;
		setSending(true);
		setFailure(null);
		try {
			const result = await onSave({
				images,
				expectedRevisionId: opened.revisionId,
				clientRequestId: attemptRef.current.clientRequestId,
			});
			if (result === true) onClose();
			else if (result) {
				setFailure(result.detail);
				setUnconfirmed(OUTCOME_UNKNOWN.includes(result.code));
			}
		} finally {
			sendingRef.current = false;
			setSending(false);
		}
	};

	return (
		<Dialog
			open
			onClose={() => {
				if (!sending) onClose();
			}}
			isDismissable={!sending}
			showCloseButton={false}
			title={t("referenceImagesChange")}
			footer={
				<div className="flex w-full justify-end gap-2">
					<Button
						variant="light"
						color="default"
						disabled={sending}
						onClick={onClose}
					>
						{t("referenceImagesCancel")}
					</Button>
					<Button
						disabled={busy || unchanged || disabled}
						isLoading={sending}
						loadingLabel={t("referenceImagesSave")}
						onClick={() => void save()}
					>
						{t("referenceImagesSave")}
					</Button>
				</div>
			}
		>
			<ReferenceImagesField
				value={images}
				onChange={setImages}
				onUploadingChange={setUploading}
				disabled={sending || unconfirmed}
			/>
			{failure ? (
				<p className="text-xs text-danger-700 font-semibold" role="alert">
					{failure}
				</p>
			) : null}
			{unconfirmed ? (
				<p className="text-xs">{t("referenceImagesUnconfirmed")}</p>
			) : null}
		</Dialog>
	);
}
