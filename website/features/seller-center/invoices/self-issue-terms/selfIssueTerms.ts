export interface SelfIssueTermPoint {
	title: string;
	description: string;
}

export const SELF_ISSUE_TERM_POINTS: readonly SelfIssueTermPoint[] = [
	{
		title: "本條款只用來展示具結流程",
		description: "這一頁示範賣家在稅務身分審核期間自行開票的同意畫面。",
	},
	{
		title: "作品集不開立真實發票",
		description: "示範專案沒有串接電子發票服務，不會產生任何發票。",
	},
	{
		title: "買家申訴只是示範資料",
		description: "申訴畫面使用虛構資料，不會通知任何人。",
	},
	{
		title: "處理期限只是畫面設定",
		description: "畫面上的處理天數只用來展示流程，不會累積任何記錄。",
	},
	{
		title: "審核天數與延長規則只是示範",
		description: "這些天數只為展示畫面，不代表任何真實的審核期限。",
	},
] as const;

export const SELF_ISSUE_DEADLINE_NOTICE =
	"畫面上的天數只用來展示流程，不是任何法定期限。";

export const SELF_ISSUE_CONSENT_LABEL =
	"我已閱讀並同意於稅務身分確認前，自行負責開立及交付發票";
