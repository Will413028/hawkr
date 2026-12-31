# httpapi：授權宣告

後台的宣告見 `adminauth/`；本檔只講顧客端。

- 每支 RPC 在 `procedures.go` 宣告可用身分，以及每個識別欄位的關係與拒絕樣子；檔案路由在同檔的 `customerFileRoutes`。缺漏或矛盾時單體不能啟動。
- 可用身分含店家的，還要在該套件的 `declaration.go` 宣告賣家能力與檢查位置，或寫明豁免理由；檔案路由寫在 `customerFileRoutes`，能力只能由解析器檢查。
- handler 只經 `rpc.Caller` 取得帳號、買家與店家，不自己解析。
- 關係是擁有、參與、有往來或憑證的識別欄位，要在 `refusal/` 有拒絕案例，名單在 `refusal/roster_test.go`。
