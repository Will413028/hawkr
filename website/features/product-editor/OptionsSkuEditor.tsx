"use client";

import { useTranslations } from "next-intl";
import AppIcon from "@/components/shared/AppIcon";
import Button from "@/components/ui/Button";
import { Input } from "@/components/ui/Input";
import {
	type AxisDraft,
	combinations,
	LIMITS,
	newAxis,
	nextKey,
	type ProductDraft,
	type SkuDraft,
	skuFor,
	stockLocked,
} from "./model";

export default function OptionsSkuEditor({
	draft,
	onChange,
	disabled,
}: {
	draft: ProductDraft;
	onChange: (patch: Partial<ProductDraft>) => void;
	disabled?: boolean;
}) {
	const t = useTranslations("productEditor.options");
	const combos = combinations(draft.axes);

	const setAxes = (axes: AxisDraft[]) => onChange({ axes });
	const patchAxis = (index: number, patch: Partial<AxisDraft>) =>
		setAxes(draft.axes.map((a, i) => (i === index ? { ...a, ...patch } : a)));
	const patchSku = (key: string, patch: Partial<SkuDraft>) =>
		onChange({
			skus: { ...draft.skus, [key]: { ...skuFor(draft, key), ...patch } },
		});

	return (
		<div className="flex flex-col gap-5">
			<div className="flex flex-col gap-4">
				{draft.axes.map((axis, ai) => (
					<fieldset
						key={axis.key}
						className="m-0 flex flex-col gap-3 rounded-lg border border-hk-border-soft p-4"
						disabled={disabled}
					>
						<legend className="px-1 text-sm font-semibold text-hk-heading">
							{t("axisTitle", { n: ai + 1 })}
						</legend>
						<Input
							variant="bordered"
							label={t("axisName")}
							value={axis.name}
							maxLength={LIMITS.axisNameRunes}
							placeholder={t("axisNamePlaceholder")}
							onChange={(e) => patchAxis(ai, { name: e.target.value })}
						/>
						<div className="flex flex-col gap-2">
							{axis.values.map((value, vi) => (
								<div key={value.key} className="flex items-end gap-2">
									<Input
										variant="bordered"
										wrapperClassName="flex-1"
										label={t("valueLabel", { n: vi + 1 })}
										value={value.text}
										maxLength={LIMITS.axisValueRunes}
										onChange={(e) =>
											patchAxis(ai, {
												values: axis.values.map((v) =>
													v.key === value.key
														? { ...v, text: e.target.value }
														: v,
												),
											})
										}
									/>
									<Button
										type="button"
										variant="bordered"
										color="default"
										isIconOnly
										aria-label={t("removeValue", { n: vi + 1 })}
										disabled={axis.values.length <= 1}
										onClick={() =>
											patchAxis(ai, {
												values: axis.values.filter((v) => v.key !== value.key),
											})
										}
									>
										<AppIcon name="delete" size={16} />
									</Button>
								</div>
							))}
						</div>
						<div className="flex flex-wrap gap-2">
							<Button
								type="button"
								variant="bordered"
								color="default"
								disabled={axis.values.length >= LIMITS.axisValues}
								onClick={() =>
									patchAxis(ai, {
										values: [
											...axis.values,
											{ key: nextKey("value"), text: "" },
										],
									})
								}
							>
								{t("addValue")}
							</Button>
							<Button
								type="button"
								variant="light"
								color="danger"
								onClick={() =>
									setAxes(draft.axes.filter((a) => a.key !== axis.key))
								}
							>
								{t("removeAxis")}
							</Button>
						</div>
					</fieldset>
				))}
				{draft.axes.length < LIMITS.axes && (
					<div>
						<Button
							type="button"
							variant="bordered"
							color="default"
							disabled={disabled}
							onClick={() => setAxes([...draft.axes, newAxis()])}
						>
							{t("addAxis")}
						</Button>
					</div>
				)}
			</div>

			<div className="flex flex-col gap-3">
				<h3 className="m-0 text-base font-semibold text-hk-heading">
					{t("skuTitle", { count: combos.length })}
				</h3>
				{combos.map((combo) => {
					const sku = skuFor(draft, combo.key);
					const label = [combo.option1, combo.option2]
						.filter(Boolean)
						.join(" / ");
					const locked = stockLocked(sku, combo);
					const name = label === "" ? t("defaultSku") : label;
					return (
						<fieldset
							key={combo.key === "" ? "default" : combo.key}
							className="m-0 grid grid-cols-1 gap-3 rounded-lg border border-hk-border-soft p-4 min-[640px]:grid-cols-[minmax(0,1fr)_repeat(3,minmax(0,8rem))] min-[640px]:items-end"
							disabled={disabled}
						>
							<legend className="sr-only">{name}</legend>
							<strong className="text-sm text-hk-heading break-words">
								{name}
							</strong>
							<Input
								variant="bordered"
								inputMode="numeric"
								label={t("price")}
								value={sku.price}
								onChange={(e) => patchSku(combo.key, { price: e.target.value })}
							/>
							<Input
								variant="bordered"
								inputMode="numeric"
								label={t("compareAt")}
								value={sku.compareAt}
								onChange={(e) =>
									patchSku(combo.key, { compareAt: e.target.value })
								}
							/>
							<Input
								variant="bordered"
								inputMode="numeric"
								label={locked ? t("stockCurrent") : t("stockInitial")}
								value={locked ? String(sku.existing?.stockQty ?? 0) : sku.stock}
								readOnly={locked}
								description={locked ? t("stockLockedHint") : undefined}
								onChange={(e) => patchSku(combo.key, { stock: e.target.value })}
							/>
						</fieldset>
					);
				})}
				{combos.length === 0 && (
					<p className="m-0 text-sm text-hk-muted">{t("noCombinations")}</p>
				)}
			</div>
		</div>
	);
}
