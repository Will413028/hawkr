import { createContextValues } from "@connectrpc/connect";
import {
	Gender,
	GenderSchema,
	ProfileSchema,
} from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import { formatDate, parseDate } from "@hawkr/api/proto/date";
import { fieldMask } from "@hawkr/api/proto/field-mask";
import { UserFacingError } from "@/lib/errors/user-facing-error";
import { buyerAppClient } from "../connect/buyer";
import { SUPPRESS_AUTH_EXPIRED } from "../connect/transport";
import { imageUri } from "../media/image";

export interface MemberProfile {
	etag?: string;

	id?: string;
	nickname?: string;

	avatarKey?: string;

	gender?: Gender;
	birthday?: string;
	phone?: string;
	email?: string;
}

export type FetchProfileOptions = { suppressAuthExpired?: boolean };

export async function fetchProfile(
	options: FetchProfileOptions = {},
): Promise<MemberProfile> {
	const { profile } = await buyerAppClient().getProfile(
		{},
		options.suppressAuthExpired
			? {
					contextValues: createContextValues().set(SUPPRESS_AUTH_EXPIRED, true),
				}
			: undefined,
	);
	const birthday = profile?.birthDate;
	return {
		etag: profile?.etag,
		id: profile?.id || undefined,
		nickname: profile?.displayName,
		avatarKey: imageUri(profile?.avatar, "avatar"),
		gender: knownGender(profile?.gender),
		birthday: birthday ? formatDate(birthday) : undefined,
		phone: profile?.phone,
	};
}

function knownGender(value: Gender | undefined): Gender | undefined {
	if (value === undefined || value === Gender.UNSPECIFIED) return undefined;
	return GenderSchema.values.some((v) => v.number === value)
		? value
		: undefined;
}

function parseBirthDate(value: string) {
	const date = parseDate(value);
	if (!date) throw new UserFacingError("生日格式不正確");
	return date;
}

export type ProfileEdit = {
	nickname: string;
	gender: Gender | undefined;
	birthDate: string;
};

export async function updateProfile(
	body: ProfileEdit,
	loaded: MemberProfile,
): Promise<void> {
	const client = buyerAppClient();
	if (!loaded.id || !loaded.etag) throw new UserFacingError("買家資料不存在");
	const birthDate = body.birthDate ? parseBirthDate(body.birthDate) : undefined;
	await client.updateProfile({
		profile: {
			id: loaded.id,
			etag: loaded.etag,
			displayName: body.nickname,
			gender: body.gender,
			birthDate,
		},
		updateMask: fieldMask(ProfileSchema, [
			"display_name",
			"gender",
			"birth_date",
		]),
	});
}

export async function updateBuyerAvatar(
	stagedToken: string,
	loaded: MemberProfile,
): Promise<string> {
	const client = buyerAppClient();
	if (!loaded.id || !loaded.etag) throw new UserFacingError("買家資料不存在");
	if (!stagedToken) throw new UserFacingError("頭像上傳尚未完成");
	const result = await client.updateProfile({
		profile: {
			id: loaded.id,
			etag: loaded.etag,
			avatarStagedToken: stagedToken,
		},
		updateMask: fieldMask(ProfileSchema, ["avatar_staged_token"]),
	});
	return imageUri(result.profile?.avatar, "avatar") ?? "";
}
