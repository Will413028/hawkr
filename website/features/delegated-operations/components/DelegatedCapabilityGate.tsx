"use client";

import { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import type * as React from "react";
import type { DelegationCapability } from "@/lib/seller-data/scope";
import { useDelegatedSession } from "../state/DelegatedSessionContext";
import DelegatedAreaUnauthorized from "./DelegatedAreaUnauthorized";

const GATE_CAPABILITY = {
	storefront: {
		read: Capability.STOREFRONT_READ,
		write: Capability.STOREFRONT_WRITE,
	},
	products: {
		read: Capability.PRODUCTS_READ,
		write: Capability.PRODUCTS_WRITE,
	},
	posts: { read: Capability.POSTS_READ, write: Capability.POSTS_WRITE },
	orders: { read: Capability.ORDERS_READ },
} as const;

type GateTarget =
	| { area: "storefront" | "products" | "posts"; level: "read" | "write" }
	| { area: "orders"; level: "read" };

function capabilityOf(target: GateTarget): DelegationCapability {
	return target.area === "orders"
		? GATE_CAPABILITY.orders.read
		: GATE_CAPABILITY[target.area][target.level];
}

export default function DelegatedCapabilityGate({
	reason,
	backSegment,
	backLabel,
	children,
	...target
}: GateTarget & {
	reason: string;

	backSegment?: string;
	backLabel?: string;
	children: React.ReactNode;
}) {
	const { hasCapability, sessionId } = useDelegatedSession();
	return (
		<DelegatedCapabilityGateView
			granted={hasCapability(capabilityOf(target))}
			reason={reason}
			backHref={
				backSegment
					? `/adm/${encodeURIComponent(sessionId)}/${backSegment}`
					: undefined
			}
			backLabel={backLabel}
		>
			{children}
		</DelegatedCapabilityGateView>
	);
}

export function DelegatedCapabilityGateView({
	granted,
	reason,
	backHref,
	backLabel,
	children,
}: {
	granted: boolean;
	reason: string;
	backHref?: string;
	backLabel?: string;
	children: React.ReactNode;
}) {
	if (granted) return <>{children}</>;
	return (
		<DelegatedAreaUnauthorized
			reason={reason}
			backHref={backHref}
			backLabel={backLabel}
		/>
	);
}
