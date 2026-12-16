"use client";

export function ToastRegions() {
	return (
		<div className="adm-toast-host">
			<div role="status" data-toast-region="status" />
			<div role="alert" data-toast-region="alert" />
		</div>
	);
}
