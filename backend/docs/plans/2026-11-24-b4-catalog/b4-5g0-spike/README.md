# B4-5g0 PDQ 移植與門檻 spike

## 結論

PDQ 核心與 C++ 參考輸出相符：8 張參考圖品質都是 100，hash 距離為 2–6；移植的 8 個 dihedral hash 與 C++ `dihedral` 輸出距離為 4–8。決策規則是品質 `≤ 49` 跳過；PDQ `≤ 17` 自動下架；PDQ `18–31` 且標題 Jaccard `≥ 0.50` 送人工審查；其他情況不處置。白底攤平後的不同內容樣本沒有 pair 落在 `≤ 17`，最近距離為 22；本次樣本沒有推翻 D50。

## 實作

`internal/platform/contentmatch/pdq` 不解碼圖片，只接收已解碼的 RGB 或 luma buffer；呼叫端負責解碼限制與 alpha 處理，透明像素先合成白底。套件依 0.299/0.587/0.114 轉亮度，對全解析度亮度做兩輪 Jarosz box filter，再取中心點降至 64×64、計算 64→16×16 DCT、中位數位元與梯度品質。Hash 使用 32-byte 固定陣列，hex 字串順序與 C++ 一致，並提供 Hamming 距離。參考影像用標準庫於測試／spike 解碼，未套用 EXIF 方向；C++ 工具也未做自動旋轉。

`internal/platform/contentmatch/textsim` 提供 NFKC、小寫、移除標點與空白後的字元 bigram set Jaccard。只使用 `golang.org/x/text`，它已在 backend 的 `go.mod`；沒有新增或升級依賴。

## 樣本與生成方式

基礎圖共 9 張：`bridge-1-original.jpg`、LabelMe `q0003.jpg`、`q0004.jpg`、`q0122.jpg`、`q0291.jpg`、`q0746.jpg`、`q1050.jpg`、`q2821.jpg`，以及 `pen-and-coaster.png`。ThreatExchange 輸入位於唯讀 checkout，commit `7bbfbf0e26e50d5ca04dbeac0a686c20176e1513`。本次重測將每張基礎圖與每個轉換樣本都先合成白底，再交給同一 RGB hash 路徑；JPEG q40 和 PNG 樣本也一致。

每張基礎圖產生 7 個同內容樣本：50%／25% bilinear resize、JPEG quality 40、中心裁切（寬高各保留 90%）、左上對齊裁切（移除右側與底部各 10% 尺寸）、35%×30% 且 alpha 155/255 的 HAWKR logo 浮水印、亮度乘 1.08。浮水印覆蓋面積是 10.5%。

不同內容樣本包括：9 張基礎圖的全部 36 個交叉 pair；9 張基礎圖各自貼在同一張灰階漸層棚拍背景、以及同一張 `q0746` 照片背景上，商品置中且影像面積固定為 50%，每個背景組各 36 個 pair。相似度統計只納入 pair 兩端品質都大於 49 的樣本，符合 ThreatExchange 建議丟棄品質 `≤ 49` 的規則；原始品質與被排除數都列於下方輸出。百分位數使用 nearest-rank，偶數筆中位數取中間兩筆平均。

## 距離量測

| 類別 | Pair 數 | 可用數 | 距離 min / median / p95 / max |
|---|---:|---:|---:|
| 同內容：resize 50% | 9 | 7 | 2 / 10 / 30 / 30 |
| 同內容：resize 25% | 9 | 7 | 6 / 24 / 106 / 106 |
| 同內容：JPEG q40 | 9 | 7 | 0 / 2 / 26 / 26 |
| 同內容：中心裁切 | 9 | 7 | 92 / 104 / 154 / 154 |
| 同內容：邊緣裁切 | 9 | 7 | 116 / 126 / 138 / 138 |
| 同內容：浮水印 | 9 | 7 | 22 / 38 / 108 / 108 |
| 同內容：亮度 +8% | 9 | 7 | 0 / 4 / 6 / 6 |
| 不同內容：基礎圖交叉 | 36 | 21 | 114 / 132 / 142 / 156 |
| 不同內容：相同棚拍背景 | 36 | 28 | 84 / 119 / 132 / 138 |
| 不同內容：相同照片背景 | 36 | 36 | 22 / 98 / 126 / 126 |
| 全部同內容 | 63 | 49 | 0 / 24 / 134 / 154 |
| 全部不同內容 | 108 | 85 | 22 / 118 / 138 / 156 |

每一組距離都由本次一致白底攤平後重測；數值與前一輪相同。

## 門檻建議

| 決策 | 規則 | 同內容結果 | 不同內容結果 | 說明 |
|---|---|---:|---:|---|
| 自動下架 | 品質 `> 49` 且 PDQ `≤ 17` | 命中 20/49、漏失 29/49 | 誤下架 0/85 | 最近不同內容距離 22，與門檻相差 5 bit；D50 條件未觸發 |
| 人工審查 | 品質 `> 49`、PDQ `18–31` 且標題 Jaccard `≥ 0.50` | 圖片單看有 8/49 落在此距離帶 | 圖片單看有 1/85 落在此距離帶 | 標題與圖片樣本未配對，無法測得合併規則的命中與誤報數 |
| 不處置 | 品質 `≤ 49`，或不符合以上規則 | — | — | 低品質樣本跳過；其餘不自動下架也不送審 |

人工審查距離帶的圖片單項結果為同內容 8 命中、41 不在帶內；不同內容 1 誤進距離帶、84 不在帶內。這些影像 pair 沒有相應的標題 pair，不能推算再套用 `Jaccard ≥ 0.50` 後的實際命中／誤報。40 組標題樣本的獨立結果列於下節。這批人工挑選樣本不是正式誤判率估計，49 個同內容與 85 個不同內容 pair 也不是實際上架流量比例。

裁切距離集中在 92–154，顯示 PDQ 對本次 10% 裁切樣本的召回弱；這些距離高於送審帶，因此不會因圖片相似度單獨進入人工佇列。

## 標題相似度

40 組手寫 zh-TW 與英文 pair（20 組同商品改寫／換序／加行銷字，20 組同類別不同容量、口味或型號）。字元 bigram Jaccard 的同商品分布 min/median/p95/max 為 `0.098/0.472/0.750/0.750`；不同商品為 `0.250/0.547/0.792/0.833`，分布重疊明顯。`score ≥ 0.50` 在單獨標題樣本中命中 9/20 同商品、漏 11/20，並誤標 13/20 不同商品。此值只作為 PDQ `18–31` 的人工審查條件，不單獨決定處置；正式門檻需以真實商品標題標註集重估。

## 參考向量與 dihedral

| 比較 | Hamming 距離（依序 orig、rot90、rot180、rot270、flipx、flipy、flipp、flipm） |
|---|---|
| 移植 hash → C++ 各圖檔預期 hash | `6, 6, 6, 2, 2, 6, 6, 6` |
| 移植 dihedral → C++ dihedral 輸出 | `6, 8, 4, 4, 4, 8, 6, 4` |
| C++ dihedral 輸出 → C++ 對應旋轉／翻轉圖檔 hash | `0, 14, 18, 8, 8, 14, 0, 18` |
| 移植 dihedral → C++ 對應旋轉／翻轉圖檔 hash | `6, 6, 14, 10, 10, 6, 6, 14` |

第二列驗證移植的 dihedral hash 與 C++ `dihedral` 輸出相符；第三、四列保留為旋轉／翻轉圖檔比較的測量值。參考 README 也提醒不要假設 PDQ dihedral 具有精確旋轉不變性。

## 重現

從 repo 根目錄執行；`-source` 與 `-out` 都是必填，生成樣本只寫到 scratchpad。取得參考資料的方式如下：

```sh
git clone --filter=blob:none --no-checkout https://github.com/facebook/ThreatExchange.git /private/tmp/te-repo
git -C /private/tmp/te-repo sparse-checkout init --cone
git -C /private/tmp/te-repo sparse-checkout set pdq/data
git -C /private/tmp/te-repo checkout 7bbfbf0e26e50d5ca04dbeac0a686c20176e1513
```

此 commit 的輸入目錄為 `/private/tmp/te-repo/pdq/data/reg-test-input`。重現命令：

```sh
GOWORK=off go -C backend run "$PWD/backend/docs/plans/2026-11-24-b4-catalog/b4-5g0-spike/main.go" \
  -source /private/tmp/te-repo/pdq/data/reg-test-input \
  -out /private/tmp/g0-samples
```

建立樣本的 harness 在本附件 `main.go`，帶 `//go:build ignore`，明確 `go run` 可執行，但不進 backend 的 `go vet ./...` 或 lint 掃描。完整原始輸出如下；命令 exit code 為 0。

```text
REFERENCE image=bridge-1-original.jpg quality=100 cpp-hamming=6
REFERENCE image=bridge-2-rotate-90.jpg quality=100 cpp-hamming=6
REFERENCE image=bridge-3-rotate-180.jpg quality=100 cpp-hamming=6
REFERENCE image=bridge-4-rotate-270.jpg quality=100 cpp-hamming=2
REFERENCE image=bridge-5-flipx.jpg quality=100 cpp-hamming=2
REFERENCE image=bridge-6-flipy.jpg quality=100 cpp-hamming=6
REFERENCE image=bridge-7-flip-plus-1.jpg quality=100 cpp-hamming=6
REFERENCE image=bridge-8-flip-minus-1.jpg quality=100 cpp-hamming=6
REFERENCE dihedral=orig quality=100 rotated-file-hamming=6 cpp-dihedral-hamming=6 cpp-self-hamming=0
REFERENCE dihedral=rot90 quality=100 rotated-file-hamming=6 cpp-dihedral-hamming=8 cpp-self-hamming=14
REFERENCE dihedral=rot180 quality=100 rotated-file-hamming=14 cpp-dihedral-hamming=4 cpp-self-hamming=18
REFERENCE dihedral=rot270 quality=100 rotated-file-hamming=10 cpp-dihedral-hamming=4 cpp-self-hamming=8
REFERENCE dihedral=flipx quality=100 rotated-file-hamming=10 cpp-dihedral-hamming=4 cpp-self-hamming=8
REFERENCE dihedral=flipy quality=100 rotated-file-hamming=6 cpp-dihedral-hamming=8 cpp-self-hamming=14
REFERENCE dihedral=flipp quality=100 rotated-file-hamming=6 cpp-dihedral-hamming=6 cpp-self-hamming=0
REFERENCE dihedral=flipm quality=100 rotated-file-hamming=14 cpp-dihedral-hamming=4 cpp-self-hamming=18
QUALITY base/bridge-1-original q=100
QUALITY same/bridge-1-original__resize50.png q=100
QUALITY same/bridge-1-original__resize25.png q=100
QUALITY same/bridge-1-original__jpeg40.jpg q=100
QUALITY same/bridge-1-original__crop-center10.png q=100
QUALITY same/bridge-1-original__crop-edge10.png q=100
QUALITY same/bridge-1-original__watermark10.png q=100
QUALITY same/bridge-1-original__brightness108.png q=100
QUALITY base/q0003 q=3
QUALITY same/q0003__resize50.png q=7
QUALITY same/q0003__resize25.png q=12
QUALITY same/q0003__jpeg40.jpg q=0
QUALITY same/q0003__crop-center10.png q=2
QUALITY same/q0003__crop-edge10.png q=7
QUALITY same/q0003__watermark10.png q=57
QUALITY same/q0003__brightness108.png q=5
QUALITY base/q0004 q=4
QUALITY same/q0004__resize50.png q=7
QUALITY same/q0004__resize25.png q=7
QUALITY same/q0004__jpeg40.jpg q=6
QUALITY same/q0004__crop-center10.png q=3
QUALITY same/q0004__crop-edge10.png q=3
QUALITY same/q0004__watermark10.png q=59
QUALITY same/q0004__brightness108.png q=5
QUALITY base/q0122 q=100
QUALITY same/q0122__resize50.png q=100
QUALITY same/q0122__resize25.png q=100
QUALITY same/q0122__jpeg40.jpg q=100
QUALITY same/q0122__crop-center10.png q=100
QUALITY same/q0122__crop-edge10.png q=100
QUALITY same/q0122__watermark10.png q=100
QUALITY same/q0122__brightness108.png q=100
QUALITY base/q0291 q=100
QUALITY same/q0291__resize50.png q=100
QUALITY same/q0291__resize25.png q=100
QUALITY same/q0291__jpeg40.jpg q=100
QUALITY same/q0291__crop-center10.png q=100
QUALITY same/q0291__crop-edge10.png q=100
QUALITY same/q0291__watermark10.png q=100
QUALITY same/q0291__brightness108.png q=100
QUALITY base/q0746 q=100
QUALITY same/q0746__resize50.png q=100
QUALITY same/q0746__resize25.png q=100
QUALITY same/q0746__jpeg40.jpg q=100
QUALITY same/q0746__crop-center10.png q=100
QUALITY same/q0746__crop-edge10.png q=100
QUALITY same/q0746__watermark10.png q=100
QUALITY same/q0746__brightness108.png q=100
QUALITY base/q1050 q=100
QUALITY same/q1050__resize50.png q=100
QUALITY same/q1050__resize25.png q=100
QUALITY same/q1050__jpeg40.jpg q=100
QUALITY same/q1050__crop-center10.png q=100
QUALITY same/q1050__crop-edge10.png q=100
QUALITY same/q1050__watermark10.png q=100
QUALITY same/q1050__brightness108.png q=100
QUALITY base/q2821 q=100
QUALITY same/q2821__resize50.png q=100
QUALITY same/q2821__resize25.png q=100
QUALITY same/q2821__jpeg40.jpg q=100
QUALITY same/q2821__crop-center10.png q=100
QUALITY same/q2821__crop-edge10.png q=100
QUALITY same/q2821__watermark10.png q=100
QUALITY same/q2821__brightness108.png q=100
QUALITY base/pen-and-coaster q=100
QUALITY same/pen-and-coaster__resize50.png q=100
QUALITY same/pen-and-coaster__resize25.png q=100
QUALITY same/pen-and-coaster__jpeg40.jpg q=100
QUALITY same/pen-and-coaster__crop-center10.png q=100
QUALITY same/pen-and-coaster__crop-edge10.png q=100
QUALITY same/pen-and-coaster__watermark10.png q=100
QUALITY same/pen-and-coaster__brightness108.png q=100
SAMPLE_SET bases=9 transforms-per-base=7 same-pairs=63 cross-base-pairs=36 studio-pairs=36 photo-pairs=36
WATERMARK_GEOMETRY width=35% height=30% alpha=155-of-255 covered-area=10.5%
SAME group=resize50 pairs=9 eligible=7 excluded-q<=49=2 distance[min/median/p95/max]=2/10.0/30/30
SAME group=resize25 pairs=9 eligible=7 excluded-q<=49=2 distance[min/median/p95/max]=6/24.0/106/106
SAME group=jpeg40 pairs=9 eligible=7 excluded-q<=49=2 distance[min/median/p95/max]=0/2.0/26/26
SAME group=crop-center10 pairs=9 eligible=7 excluded-q<=49=2 distance[min/median/p95/max]=92/104.0/154/154
SAME group=crop-edge10 pairs=9 eligible=7 excluded-q<=49=2 distance[min/median/p95/max]=116/126.0/138/138
SAME group=watermark10 pairs=9 eligible=7 excluded-q<=49=2 distance[min/median/p95/max]=22/38.0/108/108
SAME group=brightness108 pairs=9 eligible=7 excluded-q<=49=2 distance[min/median/p95/max]=0/4.0/6/6
DIFFERENT group=cross-base pairs=36 eligible=21 excluded-q<=49=15 distance[min/median/p95/max]=114/132.0/142/156
PRODUCT group=studio name=bridge-1-original footprint=50.0%
PRODUCT group=studio name=q0003 footprint=50.0%
PRODUCT group=studio name=q0004 footprint=50.0%
PRODUCT group=studio name=q0122 footprint=50.0%
PRODUCT group=studio name=q0291 footprint=50.0%
PRODUCT group=studio name=q0746 footprint=50.0%
PRODUCT group=studio name=q1050 footprint=50.0%
PRODUCT group=studio name=q2821 footprint=50.0%
PRODUCT group=studio name=pen-and-coaster footprint=50.0%
PRODUCT group=photo name=bridge-1-original footprint=50.0%
PRODUCT group=photo name=q0003 footprint=50.0%
PRODUCT group=photo name=q0004 footprint=50.0%
PRODUCT group=photo name=q0122 footprint=50.0%
PRODUCT group=photo name=q0291 footprint=50.0%
PRODUCT group=photo name=q0746 footprint=50.0%
PRODUCT group=photo name=q1050 footprint=50.0%
PRODUCT group=photo name=q2821 footprint=50.0%
PRODUCT group=photo name=pen-and-coaster footprint=50.0%
QUALITY different/studio/bridge-1-original.png q=100
QUALITY different/studio/q0003.png q=64
QUALITY different/studio/q0004.png q=37
QUALITY different/studio/q0122.png q=100
QUALITY different/studio/q0291.png q=100
QUALITY different/studio/q0746.png q=100
QUALITY different/studio/q1050.png q=100
QUALITY different/studio/q2821.png q=100
QUALITY different/studio/pen-and-coaster.png q=100
QUALITY different/photo/bridge-1-original.png q=100
QUALITY different/photo/q0003.png q=100
QUALITY different/photo/q0004.png q=100
QUALITY different/photo/q0122.png q=100
QUALITY different/photo/q0291.png q=100
QUALITY different/photo/q0746.png q=100
QUALITY different/photo/q1050.png q=100
QUALITY different/photo/q2821.png q=100
QUALITY different/photo/pen-and-coaster.png q=100
DIFFERENT group=same-studio-backdrop pairs=36 eligible=28 excluded-q<=49=8 distance[min/median/p95/max]=84/119.0/132/138
DIFFERENT group=same-photo-backdrop pairs=36 eligible=36 excluded-q<=49=0 distance[min/median/p95/max]=22/98.0/126/126
THRESHOLD_INPUT same_pairs=63 same_eligible=49 different_pairs=108 different_eligible=85
RULE auto-takedown image-distance<=17 same-hit=20 same-miss=29 different-fp=0 different-tn=85
RULE review image-distance=18..31 image-only same-hit=8 same-outside=41 different-fp=1 different-outside=84 title-gate=Jaccard>=0.50 title-image-pair-combination=not-measurable
D50 different-content-pairs-at-or-below-auto=0 names=none
DISTRIBUTION same[min/median/p95/max]=0/24.0/134/154 different[min/median/p95/max]=22/118.0/138/156
NEAREST_DIFFERENT distance=22 pair=photo/q0003/photo/q0122 qualities=100,100
NEAREST_DIFFERENT distance=34 pair=photo/q0003/photo/q0004 qualities=100,100
NEAREST_DIFFERENT distance=34 pair=photo/q0004/photo/q0122 qualities=100,100
NEAREST_DIFFERENT distance=60 pair=photo/q0003/photo/q0746 qualities=100,100
NEAREST_DIFFERENT distance=62 pair=photo/q0122/photo/q0746 qualities=100,100
NEAREST_DIFFERENT distance=68 pair=photo/q0004/photo/q0746 qualities=100,100
NEAREST_DIFFERENT distance=72 pair=photo/q0003/photo/q2821 qualities=100,100
NEAREST_DIFFERENT distance=78 pair=photo/q0122/photo/q2821 qualities=100,100
NEAREST_DIFFERENT distance=82 pair=photo/q0004/photo/q2821 qualities=100,100
NEAREST_DIFFERENT distance=84 pair=photo/q0003/photo/q1050 qualities=100,100
TITLE kind=same pair=storage-box score=0.462
TITLE kind=same pair=iphone-case score=0.704
TITLE kind=same pair=mouse score=0.750
TITLE kind=same pair=tumbler score=0.750
TITLE kind=same pair=vacuum score=0.607
TITLE kind=same pair=lego-car score=0.516
TITLE kind=same pair=air-force score=0.370
TITLE kind=same pair=pillowcase score=0.148
TITLE kind=same pair=canon-kit score=0.483
TITLE kind=same pair=billy score=0.393
TITLE kind=same pair=probiotic score=0.533
TITLE kind=same pair=switch-red score=0.273
TITLE kind=same pair=sonicare score=0.625
TITLE kind=same pair=hydroflask score=0.419
TITLE kind=same pair=samsung-ssd score=0.545
TITLE kind=same pair=kiehls-toner score=0.154
TITLE kind=same pair=airism-shirt score=0.379
TITLE kind=same pair=zenbook score=0.500
TITLE kind=same pair=wildflower score=0.098
TITLE kind=same pair=hario-v60 score=0.375
TITLE kind=different pair=iphone-storage score=0.692
TITLE kind=different pair=iphone-model score=0.792
TITLE kind=different pair=iphone-capacity score=0.652
TITLE kind=different pair=soy-milk score=0.333
TITLE kind=different pair=pudding-brand score=0.429
TITLE kind=different pair=dried-fruit score=0.500
TITLE kind=different pair=tea-flavor score=0.625
TITLE kind=different pair=coffee-roast score=0.556
TITLE kind=different pair=cookie-flavor score=0.500
TITLE kind=different pair=formula-stage score=0.636
TITLE kind=different pair=detergent-scent score=0.300
TITLE kind=different pair=dishsoap-scent score=0.538
TITLE kind=different pair=vacuum-model score=0.448
TITLE kind=different pair=switch-color score=0.692
TITLE kind=different pair=lego-model score=0.316
TITLE kind=different pair=sneaker-model score=0.250
TITLE kind=different pair=ssd-capacity score=0.833
TITLE kind=different pair=filter-size score=0.765
TITLE kind=different pair=phone-accessory score=0.579
TITLE kind=different pair=earbuds-model score=0.478
TITLE_PAIRS same=20 different=20 total=40
TITLE_DISTRIBUTION same[min/median/p95/max]=0.098/0.472/0.750/0.750 different[min/median/p95/max]=0.250/0.547/0.792/0.833
TITLE_THRESHOLD review-score>=0.50 balanced-accuracy=0.400 same-detected=9 same-missed=11 different-fp=13 different-tn=7
exit=0
```
