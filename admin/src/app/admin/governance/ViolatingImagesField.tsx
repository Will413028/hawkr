"use client";

import { Thumbnail } from "./EvidenceImages";
import {
	CLEARED_BEFORE_TEXT,
	type ImageSelection,
	type ViolatingImage,
} from "./violating-images";
import "@/styles/components/EvidenceImages.css";

interface Props {
	images: readonly ViolatingImage[];
	value: ImageSelection;
	disabled: boolean;
	onChange: (value: ImageSelection) => void;
}

const CHECK_LABEL = {
	display: "flex",
	gap: 8,
	alignItems: "center",
	minHeight: 44,
} as const;

export function ViolatingImagesField({
	images,
	value,
	disabled,
	onChange,
}: Props) {
	const toggle = (id: string, checked: boolean) =>
		onChange({
			none: false,
			ids: checked
				? [...value.ids, id]
				: value.ids.filter((selected) => selected !== id),
		});
	return (
		<fieldset className="violating-images">
			<legend className="form-label">違規圖片</legend>
			<p className="adm-operation-field-note">
				選定的圖片會用來偵測之後的重貼；沒選的不會。
			</p>
			<ul className="evidence-images">
				{images.map((image, index) => {
					const label = [`違規圖片 ${index + 1}`, image.alt]
						.filter(Boolean)
						.join("：");
					return (
						<li key={image.id}>
							<Thumbnail src={image.src} label={label} />
							<label style={CHECK_LABEL}>
								<input
									type="checkbox"
									aria-label={label}
									checked={value.ids.includes(image.id)}
									disabled={disabled}
									onChange={(e) => toggle(image.id, e.target.checked)}
								/>
								<span>圖片 {index + 1}</span>
							</label>
							{image.clearedBefore && (
								<p className="adm-operation-field-note">
									{CLEARED_BEFORE_TEXT}
								</p>
							)}
							{!image.repostDetectable && (
								<p className="adm-operation-field-note">無法偵測重貼</p>
							)}
						</li>
					);
				})}
			</ul>
			<label style={CHECK_LABEL}>
				<input
					type="checkbox"
					checked={value.none}
					disabled={disabled}
					onChange={(e) => onChange({ none: e.target.checked, ids: [] })}
				/>
				<span>沒有違規圖片</span>
			</label>
		</fieldset>
	);
}
