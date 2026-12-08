import {
	type Gender,
	GenderSchema,
} from "@hawkr/api/gen/hawkr/buyer/v1alpha1/buyer_pb";
import { buyerGender, buyerProfileGenderUnset } from "@hawkr/ui-text/keys";
import type { DropdownItem } from "@/components/ui/Dropdown";
import { optionalText, type UiText } from "@/lib/i18n/ui-text";

export const GENDER_CHOICES: readonly Gender[] = GenderSchema.values
	.filter((v) => v.number !== 0)
	.map((v) => v.number as Gender);

export function genderText(ut: UiText, gender: Gender | undefined): string {
	if (gender === undefined) return ut(buyerProfileGenderUnset());
	return optionalText(ut, buyerGender(gender)) ?? ut(buyerProfileGenderUnset());
}

export function genderOptions(ut: UiText): DropdownItem[] {
	return [
		{ value: "", label: genderText(ut, undefined), empty: true },
		...GENDER_CHOICES.map((g) => ({
			value: String(g),
			label: genderText(ut, g),
		})),
	];
}

export function genderFromValue(value: string): Gender | undefined {
	return GENDER_CHOICES.find((g) => String(g) === value);
}
