import { create } from "@bufbuild/protobuf";
import {
	type BannerAction,
	BannerAction_PopupSchema,
	BannerActionSchema,
} from "@hawkr/api/gen/hawkr/content/v1alpha1/content_pb";

export const BANNER_ACTION_TYPES = ["popup", "url", "product", "post"] as const;

export type BannerActionType = (typeof BANNER_ACTION_TYPES)[number];

export const DEFAULT_BANNER_ACTION_TYPE: BannerActionType = "popup";

export interface BannerActionForm {
	actionType: BannerActionType;
	actionUrl: string;
	actionId: string;
}

export function isBannerActionType(v: unknown): v is BannerActionType {
	return (
		typeof v === "string" &&
		(BANNER_ACTION_TYPES as readonly string[]).includes(v)
	);
}

export function actionFromProto(
	action: BannerAction | undefined,
): BannerActionForm {
	const form: BannerActionForm = {
		actionType: DEFAULT_BANNER_ACTION_TYPE,
		actionUrl: "",
		actionId: "",
	};
	const kind = action?.kind;
	switch (kind?.case) {
		case "url":
			return { ...form, actionType: "url", actionUrl: kind.value };
		case "productId":
			return { ...form, actionType: "product", actionId: kind.value };
		case "postId":
			return { ...form, actionType: "post", actionId: kind.value };
	}
	return form;
}

export function actionToProto(form: BannerActionForm): BannerAction {
	switch (form.actionType) {
		case "popup":
			return create(BannerActionSchema, {
				kind: { case: "popup", value: create(BannerAction_PopupSchema) },
			});
		case "url":
			return create(BannerActionSchema, {
				kind: { case: "url", value: form.actionUrl.trim() },
			});
		case "product":
			return create(BannerActionSchema, {
				kind: { case: "productId", value: form.actionId.trim() },
			});
		case "post":
			return create(BannerActionSchema, {
				kind: { case: "postId", value: form.actionId.trim() },
			});
	}
}
