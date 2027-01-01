"use client";

import Link from "next/link";
import CopyIconButton from "@/components/UI/CopyIconButton";
import type { ReferenceKind } from "@/lib/reference/loaders";
import {
	REFERENCE_KIND_TEXT,
	type ReferenceState,
	referenceText,
} from "@/lib/reference/text";
import { useReferences } from "@/lib/reference/use-references";
import "./Reference.css";

interface ReferenceProps {
	id: string | undefined;
	name?: string;
	code?: string;
	href?: string | null;
}

function ReferenceView({
	kind,
	id,
	state,
	code,
	href,
}: {
	kind: ReferenceKind;
	id: string;
	state: ReferenceState;
	code?: string;
	href?: string | null;
}) {
	const text = referenceText(kind, state);
	const named = state.status === "found" && state.record.name !== "";
	const shownCode =
		code || (state.status === "found" ? state.record.code : undefined);
	return (
		<span className="adm-reference">
			{href ? (
				<Link href={href} onClick={(event) => event.stopPropagation()}>
					{text}
				</Link>
			) : (
				<span className="adm-reference__name">{text}</span>
			)}
			{shownCode && <span className="adm-reference__code">{shownCode}</span>}
			{state.status === "error" && (
				<button
					type="button"
					className="adm-reference__retry"
					aria-label={`重試讀取${REFERENCE_KIND_TEXT[kind]}名稱`}
					onClick={(event) => {
						event.stopPropagation();
						state.retry();
					}}
				>
					重試
				</button>
			)}
			<CopyIconButton
				value={id}
				label={
					named
						? `${REFERENCE_KIND_TEXT[kind]}「${text}」的 ID`
						: `${REFERENCE_KIND_TEXT[kind]} ID`
				}
			/>
		</span>
	);
}

function QueriedReference({
	kind,
	id,
	code,
	href,
}: {
	kind: ReferenceKind;
	id: string;
	code?: string;
	href?: string | null;
}) {
	const state = useReferences(kind, [id])(id);
	return (
		<ReferenceView kind={kind} id={id} state={state} code={code} href={href} />
	);
}

function reference(
	kind: ReferenceKind,
	{ id, name, code, href }: ReferenceProps,
) {
	if (!id) return "-";
	return name ? (
		<ReferenceView
			kind={kind}
			id={id}
			state={{ status: "found", record: { name } }}
			code={code}
			href={href}
		/>
	) : (
		<QueriedReference kind={kind} id={id} code={code} href={href} />
	);
}

export function StoreReference({
	href,
	...props
}: ReferenceProps): React.ReactNode {
	return reference("store", {
		...props,
		href: href === undefined ? `/admin/merchants/${props.id}` : href,
	});
}

export function AdminReference(props: ReferenceProps): React.ReactNode {
	return reference("admin", props);
}

export function AccountReference(props: ReferenceProps): React.ReactNode {
	return reference("account", props);
}

export function BuyerReference(props: ReferenceProps): React.ReactNode {
	return reference("buyer", props);
}
