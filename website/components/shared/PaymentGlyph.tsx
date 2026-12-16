import AppIcon from "@/components/shared/AppIcon";
import { PAYMENT_METHOD_LABEL } from "@/lib/codemeta/enums";

export default function PaymentGlyph({
	value,

	label = PAYMENT_METHOD_LABEL[value] ?? "",
}: {
	value: string;
	label?: string;
}) {
	return (
		<AppIcon
			name="wallet"
			size={20}
			className="shrink-0"
			title={label || undefined}
		/>
	);
}
