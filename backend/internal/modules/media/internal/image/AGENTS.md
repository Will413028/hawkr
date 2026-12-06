# media/internal/image

公開圖片的辨認、解碼與重新編碼。

## 不變量

- `public/` 的圖片一律經 libvips 重新編碼（JPEG、PNG、WebP、GIF；sRGB、已套用方向、無 metadata）；辨認不出、無法解碼、超過上限永久拒絕（動態 WebP 單邊超過 16383 在標頭階段永久拒收，`TestAnimatedWebPSideOverEncoderLimitIsRejectedFromTheHeader`）；`image.Limits` 非正回 `ErrInvalidLimits`。守門：`TestFakeImageIsRejected`、`TestHeightOverDimensionLimitIsRejectedFromTheHeader`、`TestNonPositiveLimitsAreRejected`。
- PDQ 以重新編碼前、已轉 sRGB 並白底合成的已解碼像素計算，動態圖只取第一格，先縮到最長邊 512px（D53）。守門：`TestSanitizeReturnsPDQFromWhiteFlattenedPixels`、`TestAnimatedPDQUsesTheFirstFrame`。
