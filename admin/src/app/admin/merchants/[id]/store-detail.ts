import { Code, ConnectError } from "@connectrpc/connect";
import type { Measure } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";

import {
	StoreCloser,
	type StoreClosingReason,
} from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import type { PostalAddress } from "@hawkr/api/gen/hawkr/common/v1alpha1/postal_address_pb";
import { DeleteAccountResponse_DeletionState } from "@hawkr/api/gen/hawkr/identity/v1alpha1/identity_pb";
import { StoreStatus } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { goTrimmedRuneCount, trimGoSpace } from "@hawkr/api/text/server-text";
import { formatPostalAddress } from "@hawkr/twaddr/postal-address";

export const SUSPEND_WARNING_TEXT =
	"停權後買家看不到這家店與它的商品，未付款訂單會被取消，優惠券會停用。";

export const MEASURE_CREATED_TEXT =
	"已建立風險措施，賣家已停權。買家已看不到這家店；未付款訂單與優惠券會陸續取消、停用。";

export const VIOLATION_MEASURE_CREATED_TEXT = "已建立措施。";
export const LIFT_SUCCESS_TEXT =
	"已解除停權。店家符合公開條件時商品會恢復顯示，優惠券會自動恢復；已取消的訂單不會恢復。";

export const END_HINT_TEXT =
	"結束後店家符合公開條件時商品會恢復顯示，優惠券會自動恢復；已取消的訂單不會恢復。帳號還有其他生效中的措施時，要全部結束或撤銷後才會恢復公開。";
export const DELETE_ACCOUNT_WARNING_TEXT =
	"刪除整個帳號（買家與店家）。沒有未完成的訂單時立即刪除，否則等最後一筆訂單完成後自動刪除。無法復原。";

export function deletionOutcome(
	state: DeleteAccountResponse_DeletionState,
): { title: string; text: string } | undefined {
	switch (state) {
		case DeleteAccountResponse_DeletionState.DELETED:
			return {
				title: "已刪除這個帳號",
				text: "帳號與其賣家、買家角色都已移除，這一頁的資料不再有效。",
			};
		case DeleteAccountResponse_DeletionState.PENDING_ORDERS:
			return {
				title: "刪除申請已受理",
				text: "已受理。帳號有未完成的訂單，完成後會自動刪除；期間賣家只能處理訂單與售後。",
			};
		default:
			return undefined;
	}
}

export const END_SUCCESS_STILL_SUSPENDED_TEXT =
	"已結束這個措施。帳號仍有其他生效中的措施，要全部結束或撤銷後才會恢復公開。";

export const END_SUCCESS_NEUTRAL_TEXT = "已結束措施。";

export function endSuccessText(remaining: readonly Measure[]): string {
	return remaining.length > 0
		? END_SUCCESS_STILL_SUSPENDED_TEXT
		: LIFT_SUCCESS_TEXT;
}

export function lifecycleBadge(
	status: StoreStatus | undefined,
): { label: string; variant: "gray" | "warning" } | undefined {
	switch (status) {
		case StoreStatus.CLOSED:
			return { label: "已關閉", variant: "gray" };
		case StoreStatus.CLOSING:
			return { label: "關閉中", variant: "warning" };
		default:
			return undefined;
	}
}

function closingReasonLabel(reason: StoreClosingReason): string {
	switch (reason.closer) {
		case StoreCloser.ACCOUNT_OWNER:
			return "賣家關店";
		case StoreCloser.TERMINATION:
			return `終止合作（措施 ${reason.measureId}）`;
		case StoreCloser.ACCOUNT_DELETION:
			return "刪除帳號";
		default:
			return "-";
	}
}

export function closingReasonsText(
	reasons: readonly StoreClosingReason[],
): string {
	return reasons.map(closingReasonLabel).join("、") || "-";
}

export function addressText(address: PostalAddress | undefined): string {
	if (!address) return "-";
	return formatPostalAddress(address, "zh-TW") || "-";
}

export const REASON_MAX_LENGTH = 1000;

export function validateReason(
	raw: string,
	emptyMessage: string,
): string | undefined {
	const trimmed = trimGoSpace(raw);
	if (trimmed.length === 0) return emptyMessage;
	if (goTrimmedRuneCount(trimmed) > REASON_MAX_LENGTH) {
		return `理由最多 ${REASON_MAX_LENGTH} 字。`;
	}
	return undefined;
}

export type AccountEmail =
	| { state: "loading" }
	| { state: "error" }
	| { state: "notFound" }
	| { state: "ready"; email: string };

export function accountEmailOf(result: {
	error: unknown;
	data: { account?: { email: string } } | undefined;
}): AccountEmail {
	if (result.error != null) {
		return result.error instanceof ConnectError &&
			result.error.code === Code.NotFound
			? { state: "notFound" }
			: { state: "error" };
	}
	if (result.data === undefined) return { state: "loading" };
	if (!result.data.account) return { state: "error" };
	return { state: "ready", email: result.data.account.email };
}
