"use client";

import { type FormHTMLAttributes, type ReactNode, useId, useRef } from "react";
import { createPortal } from "react-dom";
import {
	ModalParentContext,
	useEscapeKey,
	useFocusTrap,
	useModalStack,
} from "@/lib/a11y";
import "./Dialog.css";
import {
	MaterialSymbol,
	type MaterialSymbolName,
} from "@hawkr/icons/material-symbol";
import { ToastRegions } from "./ToastRegions";

interface DialogBaseProps {
	onClose: () => void;

	busy?: boolean;

	ariaBusy?: boolean;

	className?: string;
	children: ReactNode;
}

interface DialogChromeProps extends DialogBaseProps {
	title: ReactNode;

	closeLabel?: string;

	tone?: "default" | "warning";

	hideClose?: boolean;

	form?: Omit<FormHTMLAttributes<HTMLFormElement>, "children" | "noValidate">;

	footer?: ReactNode;
}

export interface StandardDialogProps extends DialogChromeProps {
	variant?: "standard" | "side";

	maxWidth?: number | string;

	describedBy?: string;
}

export interface OperationDialogProps extends DialogChromeProps {
	variant: "operation";

	titleIcon?: MaterialSymbolName;

	description?: ReactNode;

	size?: "revoke" | "preflight" | "audit";

	footerClassName?: string;
}

export type DialogProps = StandardDialogProps | OperationDialogProps;

function DialogPortal({
	children,
	modalId,
}: {
	children: ReactNode;
	modalId: object;
}) {
	const scoped = (
		<ModalParentContext.Provider value={modalId}>
			{children}
		</ModalParentContext.Provider>
	);
	if (typeof document === "undefined") return scoped;
	return createPortal(scoped, document.body);
}

function classNames(...parts: (string | false | undefined)[]) {
	return parts.filter(Boolean).join(" ");
}

export default function Dialog(props: DialogProps) {
	const { onClose, busy = false, children } = props;
	const ariaBusy = props.ariaBusy ?? busy;
	const overlayRef = useRef<HTMLDivElement>(null);
	const dialogRef = useRef<HTMLDivElement>(null);
	const titleId = useId();
	const descriptionId = useId();

	const { isTopmost, id: modalId } = useModalStack(overlayRef, true);
	useEscapeKey(
		() => {
			if (!busy) onClose();
		},
		true,
		isTopmost,
	);
	useFocusTrap(dialogRef, true, isTopmost);

	const requestClose = () => {
		if (!busy) onClose();
	};
	const closeLabel = props.closeLabel ?? "關閉";

	if (props.variant === "operation") {
		const hasDescription = props.description !== undefined;
		const body = <div className="adm-operation-dialog-body">{children}</div>;
		const footer =
			props.footer === undefined ? null : (
				<div
					className={classNames(
						"adm-operation-dialog-actions",
						props.footerClassName,
					)}
				>
					{props.footer}
				</div>
			);
		return (
			<DialogPortal modalId={modalId}>
				<div ref={overlayRef} className="adm-operation-dialog-overlay">
					<div
						ref={dialogRef}
						className={classNames(
							"adm-operation-dialog",
							props.size && `adm-operation-dialog--${props.size}`,
							props.className,
						)}
						aria-labelledby={titleId}
						aria-describedby={hasDescription ? descriptionId : undefined}
						role="dialog"
						aria-modal="true"
						aria-busy={ariaBusy}
						tabIndex={-1}
					>
						<div
							className={classNames(
								"adm-operation-dialog-header",
								props.tone === "warning" &&
									"adm-operation-dialog-header--warning",
							)}
						>
							<div>
								<h2 id={titleId}>
									{props.titleIcon && <MaterialSymbol name={props.titleIcon} />}
									{props.title}
								</h2>
								{hasDescription && (
									<p id={descriptionId}>{props.description}</p>
								)}
							</div>
							{!props.hideClose && (
								<button
									type="button"
									className="adm-operation-dialog-close"
									onClick={requestClose}
									disabled={busy}
									aria-label={closeLabel}
								>
									<MaterialSymbol name="close" />
								</button>
							)}
						</div>
						{props.form ? (
							<form {...props.form} noValidate>
								{body}
								{footer}
							</form>
						) : (
							<>
								{body}
								{footer}
							</>
						)}
						<ToastRegions />
					</div>
				</div>
			</DialogPortal>
		);
	}

	const body = <div className="modal-body">{children}</div>;
	const footer =
		props.footer === undefined ? null : (
			<div className="modal-footer">{props.footer}</div>
		);
	return (
		<DialogPortal modalId={modalId}>
			<div
				ref={overlayRef}
				className={classNames(
					"modal-overlay",
					props.variant === "side" && "modal-overlay--side",
				)}
			>
				<div
					ref={dialogRef}
					className={classNames(
						"modal-content",
						props.variant === "side" && "modal-content--side",
						props.className,
					)}
					style={
						props.maxWidth === undefined
							? undefined
							: { maxWidth: props.maxWidth }
					}
					aria-labelledby={titleId}
					aria-describedby={props.describedBy}
					role="dialog"
					aria-modal="true"
					aria-busy={ariaBusy}
					tabIndex={-1}
				>
					<div
						className={classNames(
							"modal-header",
							props.tone === "warning" && "modal-header--warning",
						)}
					>
						<h3 id={titleId}>{props.title}</h3>
						{!props.hideClose && (
							<button
								type="button"
								className="modal-close"
								onClick={requestClose}
								disabled={busy}
								aria-label={closeLabel}
							>
								<MaterialSymbol name="close" />
							</button>
						)}
					</div>
					{props.form ? (
						<form {...props.form} noValidate>
							{body}
							{footer}
						</form>
					) : (
						<>
							{body}
							{footer}
						</>
					)}
					<ToastRegions />
				</div>
			</div>
		</DialogPortal>
	);
}
