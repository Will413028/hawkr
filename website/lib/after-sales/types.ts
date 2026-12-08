export const AFTER_SALE_STATUS = {
	PENDING: "0",
	RETURN_PENDING: "20",
	RETURN_SHIPPING: "25",

	RETURN_AT_STORE: "26",

	RETURN_DELIVERED: "27",

	RETURN_FAILED: "28",
	RETURN_RECEIVED: "30",

	AUTO_COMPLETED_RETURN_PENDING_TIMEOUT: "33",
	REFUNDING: "40",
	CLOSED: "50",
	REJECTED: "60",
	CANCELLED: "70",
} as const;
export type AfterSaleStatus =
	(typeof AFTER_SALE_STATUS)[keyof typeof AFTER_SALE_STATUS];

export const REFUND_TASK_STATUS = {
	PENDING: "0",
	PROCESSING: "10",
	DONE: "20",
	FAILED: "30",
	MANUAL_INTERVENTION: "40",
} as const;

export type AfterSaleGroup =
	| "all"
	| "pending"
	| "returning"
	| "refunding"
	| "closed";

export type AfterSaleTone = "success" | "warning" | "danger" | "info" | "muted";

export interface AfterSaleCase {
	caseNo: string;
	orderNo: string;

	buyerId: string;
	buyerName: string;

	avatarKey?: string;
	sellerName?: string;
	status: string;

	appealState?: string;

	reason: string;

	description: string;

	refundableAmount: string;

	refundAmount?: string;
	returnShipmentNo: string;
	returnShippingMethod: string;
	createdAt: string;
	closedAt?: string;

	processDeadline?: string;

	storePickupDeadlineAt?: string;

	shipBackDeadlineAt?: string;

	shippingAddress?: string;
}

export interface AfterSaleItem {
	orderItemId: string;
	name: string;
	image?: string;
	skuName?: string;
	quantity: number;
	price: string;
}

export interface AfterSaleEvidence {
	url: string;

	label?: string;
}

export interface AfterSaleResolution {
	resolutionType: string;
	refundAmount?: string;
	couponAmount?: string;
	couponMinSpend?: string;
	couponMessage?: string;

	rejectReason?: string;
	rejectMessage?: string;

	deductionReason?: string;

	inspectionNote?: string;
	createdAt?: string;
}

export interface AfterSaleReturnLogistics {
	method?: string;
	shipmentNo?: string;

	partnerId?: string;
	odno?: string;
	validationNo?: string;

	shipmentStatus?: string;
}

export interface AfterSaleRefundProgress {
	refundTaskStatus?: string;
	refundFailureMessage?: string;
}

export interface AfterSaleDetail extends AfterSaleCase {
	items: AfterSaleItem[];

	photos: AfterSaleEvidence[];

	sellerPhotos: AfterSaleEvidence[];
	resolutions: AfterSaleResolution[];
	returnLogistics?: AfterSaleReturnLogistics;
	refundProgress?: AfterSaleRefundProgress;

	canAppeal?: boolean;

	appealDeadline?: string;

	autoEscalated?: boolean;

	autoConfirmAt?: string;

	returnDeliveredAt?: string;

	returnProviderMessage?: string;
	returnProviderStatus?: string;
}

export interface AfterSaleArbitrationEvent {
	eventType: string;
	label: string;
	description: string;
	timestamp: string;
}

export interface AfterSaleArbitrationDecision {
	outcome: string;
	reason: string;

	refundAmount?: string;
	decidedAt?: string;
}

export interface AfterSaleArbitration {
	state: string;
	decision?: AfterSaleArbitrationDecision;
	timeline: AfterSaleArbitrationEvent[];
}

export interface AppealAfterSaleInput {
	reason: string;
	description?: string;

	evidencePhotoTokens?: string[];
}

export interface AfterSaleListResult {
	records: AfterSaleCase[];
	total: number;
}

export interface CreateAfterSaleInput {
	orderNo: string;

	reason: string;
	description: string;

	photoTokens?: string[];
}

export interface ResolveAfterSaleInput {
	caseNo: string;

	resolutionType: string;

	returnShippingMethod?: string;

	refundAmount?: string;

	couponAmount?: string;
	couponMinSpend?: string;
	couponMessage?: string;

	rejectReason?: string;
	rejectMessage?: string;
}

export interface ConfirmReceiptInput {
	caseNo: string;
	actualRefundAmount: string;

	deductionReason?: string;
	inspectionNote?: string;

	inspectionPhotoTokens?: string[];
}
