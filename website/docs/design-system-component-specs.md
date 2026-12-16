# Design System: Hawkr — Component Specs and Release Acceptance

本文件由 [`DESIGN.md`](../DESIGN.md) 拆出，收錄特定元件規格與上線驗收清單；所有品牌色、排版、layout、surface modes 與通用規則仍以 [`DESIGN.md`](../DESIGN.md) 為準。

### Date and calendar

- `DatePicker` 與 Input family 共用 flat／bordered／faded／underlined、32 / 40 / 48px 尺寸與欄位狀態；不要在同一表單另做一套日期外觀。
- 顯示預設採 `zh-TW`，可用西元或民國年；資料 wire value 維持 `YYYY-MM-DD`，date-time 維持 local `YYYY-MM-DDTHH:mm`。畫面格式、儲存格式與時區責任要分開說明。
- 支援手動輸入與 calendar 選取，min／max 不可選日期同時有 disabled 語意。日期錯誤放在欄位旁，不等到送出後才用 toast 說明。
- desktop calendar 就近錨定欄位；768px 以下以 portaled modal 呈現並鎖定背景捲動。上一月、下一月、年月跳轉與日期按鈕都要有可讀名稱。

### Tables and lists

- 只有需要跨列、跨欄比較的資料才用 semantic `table`；一般內容序列使用 `ul / ol / li`，定義資料使用 `dl`。
- 表頭描述欄位，排序按鈕可由鍵盤操作並暴露排序狀態；數字右對齊並使用 tabular numbers，文字與狀態通常左對齊。
- 專案目前沒有 canonical Table primitive。高密度賣家表格採水平捲動、固定欄寬／skeleton 對齊與必要 sticky anchor；小螢幕可保留第一欄錨點，或轉為資訊順序清楚的卡片列表。
- 整列導覽使用真正 Link，整列 action 使用真正 Button；多 action row 不可再讓整列成為不明確的 click target。
- 空表、載入、錯誤、無搜尋結果與無權限是不同狀態，文案與下一步不可共用一個泛用 placeholder。

### Media upload and crop

- `ImageUploader` 的 empty、dragging、uploading、preview、error、disabled 狀態保持同一個欄位位置；上傳進度使用可讀 status，不讓使用者猜檔案是否仍在處理。
- 明列接受格式、檔案大小、張數與用途；`accept` 只改善檔案挑選器，不是安全驗證。client 與 server 驗證失敗都要保留檔名、原因與重試方式。
- avatar、cover、商品圖與證明文件各自有固定 ratio／`cover` 或 `contain` 規則。證明文件不可因 `cover` 裁掉文字，商品圖也不應在不同卡片任意改比例。
- crop 是 opt-in 下一步；確認前不覆寫原檔，取消後回到 uploader，並維持焦點與未完成佇列。每個 preset 說明最終用途，而不是只顯示抽象比例。
- preview 的更換、移除不能只在 hover 出現；touch 與 keyboard 有等價 action。刪除已上傳素材時，依可復原性提供確認或 undo。

### Brand Logo

- **API:** 新介面只透過 `BrandLogo` 與 `brandAssets` 使用正式 horizontal、mark 或 grass 資產。
- **Default:** horizontal / md / plain；dark horizontal 使用 wheat-cream 資產。
- **Boundary:** `plain` 是品牌標準。soft、pill、solid 是相容中的表面 variant，不得推論為正式 logo 規範。
- **Clear space:** 未有獨立品牌資產規格前，工程基線以 horizontal 顯示高度的 25%、mark 的 20% 保留淨空；最小 mark 建議 mobile 32px、desktop 40px。若品牌資產規格更新，以核准資產規格覆寫。
- **Integrity:** 不拉伸、旋轉、描邊、重畫路徑、套漸層或任意換色；在複雜照片上先提供可控實色／遮罩背景，不靠 glow 補對比。
- **Current divergence:** 現行 `.brand-logo__lockup` 仍有預設 drop-shadow，與「標誌不加外光」的品牌規範有落差；不要把這個 shadow 複製到新品牌資產。

### Release acceptance

設計或實作要被視為符合本系統，至少要能回答：

1. 這個頁面屬哪一種 surface mode，主要任務與第一層資訊是什麼？
2. 顏色、字體、間距、圓角、陰影與 icon 是否來自正確 source layer？
3. 新值是 foundation、shared component 還是 route exception？名稱與範圍是否清楚？
4. primary、secondary、loading、empty、error、disabled、focus 與 selected 狀態是否齊全？
5. keyboard、touch、中文 IME、44px hit area、WCAG AA、200% zoom、reduced motion 與 dark mode 是否有 production 驗證？
6. 真實商品、職人、價格、供應、認證與成效主張是否有來源；未知資訊是否誠實降級？
7. mobile top／bottom navigation、sticky action、dialog、toast 與 route loader 是否互不遮擋？
8. 靜態設計、local test、CI、deployment 與 live runtime 證據是否被分開陳述？
