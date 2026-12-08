export const INVOICE_PROFILE_TEXT = {
	pageTitle: "常用發票資料",
	pageSubtitle: "結帳時可直接選用；沒有設定也可以，發票會保留在你的帳戶。",
	addCta: "新增發票資料",
	setDefaultCta: "設為預設",
	settingDefault: "設定中…",
	editCta: "編輯",
	deleteCta: "刪除",
	defaultChip: "預設",
	loading: "載入中…",
	emptyHint:
		"還沒有常用發票資料。結帳時不選載具也可以，發票會保留在你的帳戶，可在「發票與收據」查看與下載。",
	listError: "發票資料載入失敗，請稍後再試。",
	retry: "重試",
	labelField: "備註（選填）",
	labelPlaceholder: "例如：公司報帳、老公的手機條碼",
	setDefaultCheckbox: "設為預設",
	typeField: "發票方式",
	cancel: "取消",
	save: "儲存",
	saving: "儲存中…",
	editValueDescription: "基於安全考量，系統不會顯示完整內容，請重新輸入。",
	deleteTitle: "刪除這筆發票資料？",
	deleteBodyPlain: "刪除後結帳時就不會出現這筆資料。",
	deleteBodyDefault: "這是你的預設資料，請先指定新的預設。",
	deleteBodyLastDefault:
		"刪除後結帳將不使用載具，發票會保留在你的帳戶。要繼續刪除嗎？",
	deleteNewDefaultLabel: "請指定新的預設資料",
	deleteNewDefaultHint: "刪除預設資料前，必須先選一筆接手。",
	deleteConfirm: "刪除",
	deleting: "刪除中…",
	retryKeepsRequest: "重試會沿用同一次請求，不會重複執行。",
} as const;

export const INVOICE_PROFILE_ERROR_TEXT = {
	notFound: "這筆資料已不存在，請重新整理。",
	limitExceeded: "常用發票資料最多 20 筆，請先刪除不用的資料。",
	defaultRequired: "請先指定新的預設資料。",
	targetConflict: "統一編號、載具與捐贈碼只能擇一，請重新選擇。",
	idempotencyMismatch: "操作失敗，請重新整理後再試。",
	generic: "操作失敗，請稍後再試。",
} as const;

export const INVOICE_CARRIER_FORMAT_TEXT = {
	mobileBarcode: "手機條碼需為斜線開頭的 8 碼，例如 /AB12+34。",
	citizenCert: "自然人憑證條碼需為 2 個英文字母加 14 位數字。",
	taxId: "統一編號需為 8 位數字。",
	donation: "捐贈碼需為 3 到 7 位數字。",
	buyerName: "請輸入公司抬頭（1–60 字）。",
} as const;

export const INVOICE_CARRIER_FIELD_TEXT = {
	mobileBarcode: {
		label: "手機條碼",
		placeholder: "/ABC+123",
		description: "需為財政部核發的 8 碼手機條碼。",
	},
	citizenCert: {
		label: "自然人憑證條碼",
		placeholder: "AB12345678901234",
		description: "",
	},
	taxId: {
		label: "統一編號",
		placeholder: "請輸入 8 位統一編號",
		description: "",
	},
	buyerName: {
		label: "公司抬頭",
		placeholder: "請輸入公司抬頭",
		description: "",
	},
	donation: {
		label: "捐贈碼",
		placeholder: "請輸入 3 到 7 位捐贈碼",
		description: "",
	},
} as const;

export const INVOICE_ORDER_TEXT = {
	cardTitle: "發票與收據",
	loading: "載入中…",
	listError: "發票資料載入失敗，請稍後再試。",
	retry: "重試",
	refresh: "重新整理",
	viewDocument: "查看發票",
	downloadPdf: "下載 PDF",
	copyInvoiceNo: "複製發票號碼",
	copied: "已複製",
	fieldInvoiceNo: "發票號碼",
	fieldIssuedAt: "開立日期",
	fieldAmount: "發票金額",
	fieldCarrier: "載具",
	fieldRecipientTaxId: "買受人統編",
	fieldNotifiedEmail: "通知信箱",
	noCarrier: "無載具",

	shippingFeeNotice:
		"物流費用已包含在本張發票的銷售額中，另列的物流明細不是另一張發票。",

	taxInclusiveNotice:
		"商品明細為含稅單價，上方的銷售額則是扣除營業稅後的金額——兩者加總方式不同是正常的。您實際支付的金額為「總計」。",

	relatedWithNumber: (invoiceNo: string) => `關聯文件：${invoiceNo}`,
	relatedDocument: "查看關聯文件",
} as const;

export const INVOICE_LIST_TEXT = {
	pageTitle: "發票與收據",
	eyebrow: "INVOICE",
	subtitle: (total: number) =>
		`共 ${total} 筆發票與收據。點任一筆可查看完整內容。`,
	loading: "載入中…",
	tableCaption: "發票與收據列表",
	colIssuedAt: "開立日期",
	colInvoiceNo: "發票號碼",

	colIssuer: "開立人",
	colKind: "類型",
	colAmount: "金額",
	colStatus: "狀態",
	viewDetail: "查看詳情",
	emptyTitle: "還沒有任何發票或收據",
	emptyBody: "完成訂單後，發票會自動開立並顯示在這裡。",
	filteredEmptyTitle: "沒有符合條件的發票或收據",
	filteredEmptyBody: "試著調整日期或類型條件。",
	clearFilters: "清除篩選",
	errorBody: "發票紀錄載入失敗，請稍後再試。",
	retry: "重試",
	filterKindLabel: "文件類型",

	filterStatusLabel: "文件狀態",
	filterAll: "全部",
	dateFrom: "起始日期",
	dateTo: "結束日期",
	datePlaceholder: "YYYY-MM-DD",
	dateInvalid: "請輸入 YYYY-MM-DD 格式的日期",
} as const;

export const INVOICE_DOCUMENT_TEXT = {
	pageTitle: "發票與收據",
	eyebrow: "INVOICE",
	back: "← 回訂單詳情",
	backToOrders: "← 回訂單列表",
	loading: "載入中…",
	notFoundTitle: "找不到這份文件",

	notFoundBody: "這份文件可能已被移除，或連結不正確。",
	voidedTitle: "這張發票已作廢",
	voidedBody: "作廢後平台已重新開立新的發票，你可以在下方的文件歷程查看。",
	cardDocument: "文件資訊",
	cardAmount: "金額明細",
	cardTimeline: "文件歷程",
	fieldKind: "文件類型",
	fieldInvoiceNo: "發票號碼",
	fieldIssuedAt: "開立日期",
	fieldIssuer: "開立人",
	fieldIssuerTaxId: "開立人統編",

	fieldIssuerTaxStatus: "稅籍狀態",
	fieldRecipient: "買受人名稱",
	fieldRecipientTaxId: "買受人統編",
	fieldCarrier: "載具",

	fieldSalesExTax: "未稅銷售額",
	fieldSalesInclTax: "銷售額（含稅）",
	fieldTax: "稅額",
	fieldTotal: "總計",
	zeroRatedNote: "本文件適用零稅率。",
	taxExemptNote: "本文件為免稅。",
	lineSubtotal: "小計",
	downloadPdf: "下載 PDF",
	relatedDocument: "查看關聯文件",
	emptyTimeline: "目前沒有歷程紀錄。",
	cardResend: "沒收到通知？",
	resendBody: "可以請系統再寄一次到你的原始通知信箱。先確認一下垃圾郵件匣。",
	resendAction: "重寄通知",
	resendSending: "寄送中…",

	resendSentFallback: "已重新寄出。",

	resendThrottled: "剛剛才寄過，10 分鐘內不會重複寄送。請稍後再試。",
	resendFailed: "寄送失敗，請稍後再試。",
} as const;

export const INVOICE_CHECKOUT_TEXT = {
	fieldState: "發票處理狀態",
	fieldCarrier: "發票方式",
	fieldNotifiedEmail: "通知信箱",

	pendingValue: "—",
} as const;

export const INVOICE_COMPLAINT_TEXT = {
	entryCta: "沒有收到？提出申訴",

	notOpenYet: (opensAt: string) => `${opensAt} 之後可提出申訴`,

	createTitle: "提出申訴",

	createDescription: "我們會通知賣家處理，並在有進度時通知你。",
	fieldOrderNo: "訂單編號",
	fieldSeller: "賣家",
	fieldExpectedDoc: "應收到的文件",
	fieldReason: "申訴原因",
	reasonNotReceived: "未收到發票或收據",
	descriptionLabel: "補充說明（選填）",
	descriptionPlaceholder:
		"例如：已超過三天仍未收到 Email，也在垃圾信件匣找過了。",
	slaHint: "賣家需於 3 個工作天內處理",
	submitCta: "送出申訴",
	submitting: "送出申訴中",
	cancel: "取消",

	sectionTitle: "發票申訴",
	caseNoLabel: (caseNo: string) => `案件編號 ${caseNo}`,
	copyCaseNo: "複製案件編號",
	copied: "已複製",
	reopenedChip: "已重啟",
	historyTitle: "處理歷程",
	createdAction: "已提出申訴",
	actorSeller: "賣家",
	actorAdmin: "平台",
	loadError: "申訴案件載入失敗，請稍後再試。",
	retry: "重試",

	buyerReviewDue: (deadline: string) =>
		`${deadline} 前可提出異議，逾期視為已解決`,

	rejectCta: "這樣沒有解決",
	rejectTitle: "這樣沒有解決",
	rejectDescription:
		"我們會把案件轉給平台客服處理。請說明你還缺什麼，這會直接給客服看。",
	rejectFieldLabel: "請說明還缺什麼",
	rejectToast: "已轉由平台處理",

	withdrawCta: "撤回申訴",
	withdrawTitle: "要撤回這件申訴嗎？",

	withdrawDescription:
		"撤回後案件會關閉。如果之後仍未收到文件，你可以再次提出申訴。",
	withdrawConfirm: "撤回申訴",
	withdrawToast: "申訴已撤回",

	reopenCta: "重新提出",
	reopenTitle: "重新提出這件申訴",
	reopenDescription: (remaining: number) =>
		remaining >= 2
			? "賣家會再收到一次通知，處理期限重新計算 3 個工作天。每件申訴最多可重新提出 2 次。"
			: "賣家會再收到一次通知，處理期限重新計算 3 個工作天。你還可以再重新提出 1 次。",
	reopenFieldLabel: "補充說明（選填）",
	reopenConfirm: "重新提出",
	reopenToast: "已重新提出申訴",

	reopenCooldown: (allowedAfter: string) => `${allowedAfter} 之後可重新提出`,
	reopenExhausted: "已重新提出 2 次，如仍未解決請聯絡客服",

	createdToastTitle: "申訴已送出",
	createdToastBody: (caseNo: string) =>
		`案件編號 ${caseNo}，我們會通知賣家處理。`,

	retryKeepsRequest: "重試會沿用同一次請求，不會重複執行。",
} as const;

export const INVOICE_COMPLAINT_ERROR_TEXT = {
	notFound: "找不到這件申訴，請重新整理後再試一次。",

	notOpenYet: "這筆訂單還不能提出申訴，請稍後再試。",

	versionConflict: "這件申訴剛剛有新的進度，請重新整理後再試一次。",
	idempotencyMismatch: "操作失敗，請重新整理後再試。",
	generic: "操作失敗，請稍後再試。",
} as const;
