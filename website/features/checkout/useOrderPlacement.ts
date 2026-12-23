"use client";

import {
	create,
	type DescMessage,
	fromJsonString,
	type MessageInitShape,
	type MessageShape,
	toJson,
} from "@bufbuild/protobuf";
import { errorText } from "@hawkr/api/connect/errors";
import { OrderStatus } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import * as React from "react";
import {
	clearAttempt,
	openAttempt,
	storedAttempt,
} from "@/lib/checkout/attempt";
import { checkoutFailure } from "@/lib/checkout/failure";
import {
	type PayOutcome,
	payOrders,
	type StripeHandle,
} from "@/lib/checkout/pay";
import {
	clearPlacedCheckout,
	readPlacedCheckout,
	writePlacedCheckout,
} from "@/lib/checkout/placed";
import { orderingAppClient } from "@/lib/connect/ordering";
import { useBFCacheReset } from "@/lib/hooks/useBFCacheReset";
import { useRefreshBuyerOrders } from "@/lib/hooks/useBuyerOrders";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import { createPayment } from "@/lib/payments/api";

export interface CreatedOrders {
	orderNos: string[];
	payOrderNos: string[];
}

interface Options<S extends DescMessage, C extends CreatedOrders> {
	marker: string;
	ownsAttempt: (scope: string) => boolean;
	schema: S;
	send: (request: MessageShape<S>, key: string) => Promise<C>;
	onRestore?: () => void;
	onInvalid: (message: string) => void;
	onRejected: (error: unknown) => void;
	onCreated: (created: C, scope: string) => void;
}

type Status = "checking" | "check-failed" | "leaving" | "ready";

interface Placed {
	orderNo: string;
	message?: string;
	unfinished: boolean;
}

export function useOrderPlacement<
	S extends DescMessage,
	C extends CreatedOrders,
>(options: Options<S, C>) {
	const router = useObservedRouter("checkout");
	const refreshOrders = useRefreshBuyerOrders();
	const defaults = useDefaultErrorText();
	const latest = React.useRef({ options, router, defaults });
	latest.current = { options, router, defaults };

	const [status, setStatus] = React.useState<Status>("checking");
	const [checkError, setCheckError] = React.useState("");
	const [uncertain, setUncertain] = React.useState<{
		message?: string;
		unsendable?: boolean;
	} | null>(null);
	const [placed, setPlaced] = React.useState<Placed | null>(null);
	const [submitting, setSubmitting] = React.useState(false);
	const submittingRef = React.useRef(false);
	const heldRef = React.useRef(false);
	heldRef.current = submitting || uncertain !== null || placed !== null;
	const turnRef = React.useRef(0);
	const { marker } = options;

	const leave = React.useCallback((path: string) => {
		setStatus("leaving");
		latest.current.router.replace(path);
	}, []);

	const restore = React.useCallback(() => {
		if (submittingRef.current) return;
		turnRef.current += 1;
		const turn = turnRef.current;
		setPlaced(null);
		latest.current.options.onRestore?.();
		if (storedAttempt(latest.current.options.ownsAttempt)) {
			setUncertain((value) => value ?? {});
			setStatus("ready");
			return;
		}
		setUncertain(null);
		const remembered = readPlacedCheckout();
		if (remembered?.scope !== marker) {
			setStatus("ready");
			return;
		}
		setStatus("checking");
		const path = encodeURIComponent(remembered.orderNo);
		const read = async () => {
			const { order } = await orderingAppClient().getOrder({
				orderNo: remembered.orderNo,
			});
			if (!order) throw new Error("GetOrder returned no order");
			return order;
		};
		read().then(
			(order) => {
				if (turn !== turnRef.current) return;
				if (order.status === OrderStatus.PENDING_PAYMENT) {
					leave(`/orders/${path}`);
					return;
				}
				clearPlacedCheckout();
				if (order.status === OrderStatus.CANCELLED) {
					setStatus("ready");
				} else {
					leave(`/checkout/success?order=${path}`);
				}
			},
			(error) => {
				if (turn !== turnRef.current) return;
				setCheckError(errorText(error, latest.current.defaults));
				setStatus("check-failed");
			},
		);
	}, [marker, leave]);

	React.useEffect(() => {
		restore();
	}, [restore]);

	useBFCacheReset(() => {
		submittingRef.current = false;
		setSubmitting(false);
		restore();
	});

	const finish = (orderNo: string, outcome: PayOutcome) => {
		const path = encodeURIComponent(orderNo);
		if (outcome.kind === "succeeded") {
			latest.current.router.push(`/checkout/success?order=${path}`);
		} else if (outcome.kind === "payment-page") {
			latest.current.router.push(`/orders/${path}`);
		} else {
			setPlaced({ orderNo, message: outcome.message, unfinished: true });
		}
	};

	const deliver = async (
		scope: string,
		request: MessageShape<S>,
		key: string,
		handle: StripeHandle | null,
		resent: boolean,
	) => {
		const current = latest.current.options;
		let created: C;
		try {
			created = await current.send(request, key);
		} catch (error) {
			if (checkoutFailure(error).rejected) {
				clearAttempt(scope);
				setUncertain(null);
				latest.current.options.onRejected(error);
			} else {
				setUncertain({
					message: errorText(error, latest.current.defaults),
				});
			}
			return;
		}
		const orderNo = created.payOrderNos[0] ?? created.orderNos[0];
		setUncertain(null);
		setPlaced({ orderNo, unfinished: false });
		writePlacedCheckout({ scope: marker, orderNo });
		clearAttempt(scope);
		latest.current.options.onCreated(created, scope);
		void refreshOrders();
		if (created.payOrderNos.length === 0 || !handle) {
			if (resent) setStatus("leaving");
			if (created.payOrderNos.length > 0) {
				await createPayment(created.payOrderNos).catch(() => undefined);
			}
			latest.current.router.push(
				created.payOrderNos.length === 0
					? `/checkout/success?order=${encodeURIComponent(orderNo)}`
					: `/orders/${encodeURIComponent(orderNo)}`,
			);
			return;
		}
		try {
			finish(orderNo, await payOrders(handle, created.payOrderNos));
		} catch (error) {
			setPlaced({
				orderNo,
				message: errorText(error, latest.current.defaults),
				unfinished: true,
			});
		}
	};

	const exclusively = (work: () => Promise<void>) => {
		if (submittingRef.current) return;
		submittingRef.current = true;
		setSubmitting(true);
		void work().finally(() => {
			submittingRef.current = false;
			setSubmitting(false);
		});
	};

	return {
		cleared: status === "ready",
		status,
		checkError,
		uncertain,
		placed,
		submitting,
		isHeld: React.useCallback(
			() => submittingRef.current || heldRef.current,
			[],
		),
		recheck: restore,
		submit: (
			scope: string,
			handle: StripeHandle | null,
			content: MessageInitShape<S>,
		) => {
			if (uncertain || placed) return;
			exclusively(async () => {
				if (handle) {
					const submitted = await handle.elements.submit();
					if (submitted.error) {
						latest.current.options.onInvalid(submitted.error.message ?? "");
						return;
					}
				}
				const { schema } = latest.current.options;
				const request = create(schema, content);
				const fingerprint = JSON.stringify(toJson(schema, request));
				const key = openAttempt(scope, fingerprint);
				await deliver(scope, request, key, handle, false);
			});
		},
		resend: () => {
			const attempt = storedAttempt(latest.current.options.ownsAttempt);
			if (!attempt) {
				restore();
				return;
			}
			let request: MessageShape<S>;
			try {
				request = fromJsonString(
					latest.current.options.schema,
					attempt.fingerprint,
				);
			} catch {
				setUncertain({ unsendable: true });
				return;
			}
			exclusively(() =>
				deliver(attempt.scope, request, attempt.key, null, true),
			);
		},
		discard: () => {
			if (submittingRef.current) return;
			const attempt = storedAttempt(latest.current.options.ownsAttempt);
			if (attempt) clearAttempt(attempt.scope);
			restore();
		},
	};
}

export type OrderPlacement = Pick<
	ReturnType<typeof useOrderPlacement>,
	| "status"
	| "checkError"
	| "uncertain"
	| "submitting"
	| "recheck"
	| "resend"
	| "discard"
>;
