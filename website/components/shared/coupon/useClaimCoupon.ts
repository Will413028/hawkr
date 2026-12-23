"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import { useQueryClient } from "@tanstack/react-query";
import { useTranslations } from "next-intl";
import * as React from "react";
import { useAuth } from "@/lib/auth/context";
import { useBuyerGate } from "@/lib/auth/useBuyerGate";
import { actionErrorText } from "@/lib/connect/error-text";
import { type CouponItem, claimCouponVoucher } from "@/lib/coupons/repo";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { updateUrlParams } from "@/lib/navigation/url-params";
import { useLoginRequiredOverlay } from "@/lib/state/use-login-required-overlay";

export const CLAIM_PARAM = "claimCoupon";
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

function redirectToClaim(campaignId: string): string {
	const url = new URL(window.location.href);
	url.searchParams.set(CLAIM_PARAM, campaignId);
	return `${url.pathname}${url.search}`;
}

export interface ClaimFailure {
	name: string;
	reason: string;
}

export function useClaimCoupon() {
	const t = useTranslations("coupons");
	const { status } = useAuth();
	const queryClient = useQueryClient();
	const errorDefaults = useDefaultErrorText();
	const [claimed, setClaimed] = React.useState<CouponItem[]>([]);
	const [pendingId, setPendingId] = React.useState<string | null>(null);
	const [failure, setFailure] = React.useState<ClaimFailure | null>(null);
	const inFlight = React.useRef(false);
	const targetRef = React.useRef("");

	const loginPayload = React.useMemo(
		() => ({
			title: t("loginTitle"),
			description: t("loginDescription"),
			actionLabel: t("loginAction"),
		}),
		[t],
	);
	const openLoginRequired = useLoginRequiredOverlay(loginPayload);
	const requireLogin = React.useCallback(() => {
		openLoginRequired({ redirect: redirectToClaim(targetRef.current) });
	}, [openLoginRequired]);
	const { buyerGate, authWaiting } = useBuyerGate(requireLogin);

	const run = async (campaignId: string, coupon?: CouponItem) => {
		if (inFlight.current) return;
		inFlight.current = true;
		setPendingId(campaignId);
		setFailure(null);
		try {
			const voucher = await claimCouponVoucher(campaignId);
			const shown = coupon ?? voucher;
			if (shown) {
				setClaimed((current) => [
					...current.filter((item) => item.templateId !== campaignId),
					{ ...shown, templateId: campaignId },
				]);
			}
			void queryClient.invalidateQueries({ queryKey: ["buyer"] });
		} catch (error) {
			if (
				error instanceof ConnectError &&
				error.code === Code.Unauthenticated
			) {
				requireLogin();
			} else {
				setFailure({
					name: coupon?.name ?? t("allTitle"),
					reason: actionErrorText(error, errorDefaults),
				});
				void queryClient.invalidateQueries({ queryKey: ["buyer"] });
			}
		} finally {
			inFlight.current = false;
			setPendingId(null);
		}
	};

	const claim = (coupon: CouponItem) => {
		const campaignId = coupon.templateId ?? coupon.id;
		targetRef.current = campaignId;
		buyerGate(() => void run(campaignId, coupon));
	};

	const resumeRef = React.useRef<(campaignId: string) => void>(() => {});
	resumeRef.current = (campaignId) => {
		targetRef.current = campaignId;
		buyerGate(() => void run(campaignId));
	};

	React.useEffect(() => {
		if (status !== "signedIn") return;
		const campaignId = new URLSearchParams(window.location.search).get(
			CLAIM_PARAM,
		);
		if (campaignId === null) return;
		updateUrlParams({ [CLAIM_PARAM]: null }, { replace: true });
		if (UUID.test(campaignId)) resumeRef.current(campaignId);
	}, [status]);

	return { claim, claimed, pendingId, failure, authWaiting };
}
