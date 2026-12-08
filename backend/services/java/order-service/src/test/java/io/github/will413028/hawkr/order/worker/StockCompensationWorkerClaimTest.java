package io.github.will413028.hawkr.order.worker;

import io.github.will413028.hawkr.order.constant.OrderConstants;
import io.github.will413028.hawkr.order.entity.StockTxRecordEntity;
import io.github.will413028.hawkr.order.grpc.client.ProductGrpcClient;
import io.github.will413028.hawkr.order.repository.StockTxRecordRepository;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.mockito.InOrder;

import java.time.LocalDateTime;
import java.util.List;

import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyInt;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.inOrder;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.verifyNoInteractions;
import static org.mockito.Mockito.when;

class StockCompensationWorkerClaimTest {
    private static StockTxRecordEntity record(String txId, String phase) {
        StockTxRecordEntity r = new StockTxRecordEntity();
        r.setStockTxId(txId);
        r.setOrderNo("ORD1");
        r.setPhase(phase);
        r.setRetryCount(0);
        r.setPayloadSnapshot("[{\"skuId\":\"0192f3a4-7b1c-7d2e-8f3a-000000000001\",\"quantity\":2}]");
        return r;
    }

    @Test
    @DisplayName("claim 回 0（另一個 pod 已認領）→ 兩個迴圈都不打 gRPC、不寫任何狀態")
    void claimLost_doesNothingInEitherLoop() {
        StockTxRecordRepository repo = mock(StockTxRecordRepository.class);
        ProductGrpcClient product = mock(ProductGrpcClient.class);
        when(repo.findPendingCompensation(anyInt()))
                .thenReturn(List.of(record("TX1", OrderConstants.STOCK_TX_PHASE_DEDUCT)));
        when(repo.findFailedRestores(anyInt()))
                .thenReturn(List.of(record("TX2", OrderConstants.STOCK_TX_PHASE_RESTORE)));
        when(repo.claimForCompensation(anyString(), anyString(), any())).thenReturn(0);

        new StockCompensationWorker(repo, product).compensate();

        verifyNoInteractions(product);
        verify(repo, never()).updateStatus(anyString(), anyString(), anyString());
        verify(repo, never()).updateFailed(anyString(), anyString(), anyString(), anyString(), anyInt());
        verify(repo, never()).markManualIntervention(anyString(), anyString());
        verify(repo, never()).insertRestoreIfAbsent(anyString(), anyString(), anyString(), anyString(), anyString());
    }

    @Test
    @DisplayName("claim 回 1 → 才打 restoreStock，且 claim 嚴格先於 gRPC（InOrder）")
    void claimWon_callsGrpcAfterClaim() {
        StockTxRecordRepository repo = mock(StockTxRecordRepository.class);
        ProductGrpcClient product = mock(ProductGrpcClient.class);
        when(repo.findPendingCompensation(anyInt()))
                .thenReturn(List.of(record("TX1", OrderConstants.STOCK_TX_PHASE_DEDUCT)));
        when(repo.findFailedRestores(anyInt())).thenReturn(List.of());
        when(repo.claimForCompensation(eq("TX1"), anyString(), any())).thenReturn(1);
        when(product.restoreStock(eq("TX1"), any()))
                .thenReturn(io.github.will413028.hawkr.product.grpc.StockOperationResponse.newBuilder()
                        .setStatus(io.github.will413028.hawkr.common.utils.code.StockOperationStatus.SUCCESS.value())
                        .build());

        new StockCompensationWorker(repo, product).compensate();

        InOrder order = inOrder(repo, product);
        order.verify(repo).claimForCompensation(eq("TX1"), eq(OrderConstants.STOCK_TX_PHASE_DEDUCT), any());
        order.verify(product).restoreStock(eq("TX1"), any());
    }

    @Test
    @DisplayName("claim 帶未來租約時間（lease），長度 = CLAIM_LEASE_SEC")
    void claimUsesFutureLease() {
        StockTxRecordRepository repo = mock(StockTxRecordRepository.class);
        ProductGrpcClient product = mock(ProductGrpcClient.class);
        when(repo.findPendingCompensation(anyInt()))
                .thenReturn(List.of(record("TX1", OrderConstants.STOCK_TX_PHASE_DEDUCT)));
        when(repo.findFailedRestores(anyInt())).thenReturn(List.of());
        when(repo.claimForCompensation(anyString(), anyString(), any())).thenReturn(0);

        LocalDateTime before = io.github.will413028.hawkr.common.utils.DateTimeUtils.nowUtc();
        new StockCompensationWorker(repo, product).compensate();

        ArgumentCaptor<LocalDateTime> leaseCaptor = ArgumentCaptor.forClass(LocalDateTime.class);
        verify(repo).claimForCompensation(eq("TX1"), anyString(), leaseCaptor.capture());
        assertTrue(!leaseCaptor.getValue()
                        .isBefore(before.plusSeconds(StockCompensationWorker.CLAIM_LEASE_SEC)),
                "租約必須是 now + CLAIM_LEASE_SEC 的未來時間——寫 now 或過去即退化成永久旗標");
    }

    @Test
    @DisplayName("R4-P1-2：租約基準取 claim 當下——後一筆的租約嚴格晚於前一筆（迴圈外只算一次會轉紅）")
    void leaseBaselineIsTakenPerItemNotPerTick() {
        StockTxRecordRepository repo = mock(StockTxRecordRepository.class);
        ProductGrpcClient product = mock(ProductGrpcClient.class);
        when(repo.findPendingCompensation(anyInt())).thenReturn(List.of(
                record("TX_SLOW", OrderConstants.STOCK_TX_PHASE_DEDUCT),
                record("TX_NEXT", OrderConstants.STOCK_TX_PHASE_DEDUCT)));
        when(repo.findFailedRestores(anyInt())).thenReturn(List.of());
        when(repo.claimForCompensation(anyString(), anyString(), any())).thenReturn(1);
        when(product.restoreStock(anyString(), any())).thenAnswer(inv -> {
            Thread.sleep(40L);
            return io.github.will413028.hawkr.product.grpc.StockOperationResponse.newBuilder()
                    .setStatus(io.github.will413028.hawkr.common.utils.code.StockOperationStatus.SUCCESS.value())
                    .build();
        });

        new StockCompensationWorker(repo, product).compensate();

        ArgumentCaptor<LocalDateTime> leases = ArgumentCaptor.forClass(LocalDateTime.class);
        verify(repo, org.mockito.Mockito.times(2))
                .claimForCompensation(anyString(), anyString(), leases.capture());
        long deltaMs = java.time.Duration
                .between(leases.getAllValues().get(0), leases.getAllValues().get(1)).toMillis();

        assertTrue(deltaMs >= 20L,
                "第二筆的租約必須明顯晚於第一筆（實測差 " + deltaMs + " ms）。"
                        + "兩者相等 ⇒ 租約基準在迴圈外只算一次 ⇒ 40 筆 × 10 秒 = 400 秒的批次上界"
                        + "已超過 300 秒租約，後段項目在 claim 當下租約就已過期。");
    }

    @Test
    @DisplayName("payload 解析不出 UUID 的 skuId（舊的數字 ID）→ 轉人工處理，不打 gRPC，不留在掃描範圍")
    void unparsablePayload_marksManualIntervention() {
        StockTxRecordRepository repo = mock(StockTxRecordRepository.class);
        ProductGrpcClient product = mock(ProductGrpcClient.class);
        StockTxRecordEntity legacy = record("TX_OLD", OrderConstants.STOCK_TX_PHASE_DEDUCT);
        legacy.setPayloadSnapshot("[{\"skuId\":\"5150\",\"quantity\":2}]");
        when(repo.findPendingCompensation(anyInt())).thenReturn(List.of(legacy));
        when(repo.findFailedRestores(anyInt())).thenReturn(List.of());
        when(repo.claimForCompensation(anyString(), anyString(), any())).thenReturn(1);

        new StockCompensationWorker(repo, product).compensate();

        verify(repo).markManualIntervention("TX_OLD", OrderConstants.STOCK_TX_PHASE_DEDUCT);
        verifyNoInteractions(product);
    }

    @Test
    @DisplayName("payload 為空陣列 → 同樣轉人工處理")
    void emptyPayload_marksManualIntervention() {
        StockTxRecordRepository repo = mock(StockTxRecordRepository.class);
        ProductGrpcClient product = mock(ProductGrpcClient.class);
        StockTxRecordEntity empty = record("TX_EMPTY", OrderConstants.STOCK_TX_PHASE_DEDUCT);
        empty.setPayloadSnapshot("[]");
        when(repo.findPendingCompensation(anyInt())).thenReturn(List.of(empty));
        when(repo.findFailedRestores(anyInt())).thenReturn(List.of());
        when(repo.claimForCompensation(anyString(), anyString(), any())).thenReturn(1);

        new StockCompensationWorker(repo, product).compensate();

        verify(repo).markManualIntervention("TX_EMPTY", OrderConstants.STOCK_TX_PHASE_DEDUCT);
        verifyNoInteractions(product);
    }
}
