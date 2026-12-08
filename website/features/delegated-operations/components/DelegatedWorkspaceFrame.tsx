"use client";

import * as React from "react";
import DelegatedSellerDataProvider from "../state/DelegatedSellerDataProvider";
import { useDelegatedSession } from "../state/DelegatedSessionContext";
import { canRenderDelegatedWorkspace } from "../state/session";
import AdmRail from "./AdmRail";
import AdmTopNav from "./AdmTopNav";
import DelegatedSellerSidebar from "./DelegatedSellerSidebar";
import OperationBlockedState from "./OperationBlockedState";
import OperationContextBar from "./OperationContextBar";
import OperationEndDialog from "./OperationEndDialog";

export default function DelegatedWorkspaceFrame({
	storeId,
	children,
}: {
	storeId: string;
	children: React.ReactNode;
}) {
	const { state, loading, returnUrl, endSession, ending } =
		useDelegatedSession();
	const [endDialogOpen, setEndDialogOpen] = React.useState(false);

	if (loading) {
		return (
			<div className="adm-blocked" aria-busy="true">
				<div className="adm-blocked__card">
					<p className="adm-blocked__body" role="status">
						正在確認代行工作階段…
					</p>
				</div>
			</div>
		);
	}

	if (!canRenderDelegatedWorkspace(state)) {
		return (
			<OperationBlockedState
				state={state}
				returnUrl={returnUrl}
				onRetryEnd={endSession}
				retryingEnd={ending}
			/>
		);
	}

	return (
		<div className="adm-workspace">
			<AdmRail />
			<div className="adm-workspace__main">
				<AdmTopNav storeId={storeId} />
				<div className="seller-shell" data-hk-seller-workspace-ready>
					<DelegatedSellerSidebar
						storeId={storeId}
						onRequestEnd={() => setEndDialogOpen(true)}
					/>
					<div className="seller-main">
						<OperationContextBar onRequestEnd={() => setEndDialogOpen(true)} />

						<DelegatedSellerDataProvider storeId={storeId}>
							{children}
						</DelegatedSellerDataProvider>
					</div>
				</div>
			</div>
			<OperationEndDialog
				open={endDialogOpen}
				onClose={() => setEndDialogOpen(false)}
			/>
		</div>
	);
}
