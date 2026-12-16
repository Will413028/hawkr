package io.github.will413028.hawkr.order.worker;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.common.utils.code.StockOperationStatus;
import io.github.will413028.hawkr.order.constant.OrderConstants;
import io.github.will413028.hawkr.order.entity.StockTxRecordEntity;
import io.github.will413028.hawkr.order.grpc.client.ProductGrpcClient;
import io.github.will413028.hawkr.order.repository.StockTxRecordRepository;
import io.github.will413028.hawkr.product.grpc.StockItem;
import io.github.will413028.hawkr.product.grpc.StockOperationResponse;
import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

import java.time.LocalDateTime;
import java.util.List;

@Component
public class StockCompensationWorker {
    private static final ObsLogger log = ObsLogger.forClass(StockCompensationWorker.class);
    private static final ObjectMapper MAPPER = new ObjectMapper();
    private static final int BATCH_SIZE = 20;
    private static final int MAX_RETRY_COUNT = OrderConstants.DEFAULT_MAX_RETRY_COUNT;

    static final long CLAIM_LEASE_SEC = 300L;

    private final StockTxRecordRepository stockTxRecordRepository;
    private final ProductGrpcClient productGrpcClient;

    public StockCompensationWorker(StockTxRecordRepository stockTxRecordRepository,
                                   ProductGrpcClient productGrpcClient) {
        this.stockTxRecordRepository = stockTxRecordRepository;
        this.productGrpcClient = productGrpcClient;
    }

    @Scheduled(fixedDelay = 60000, initialDelay = 30000)
    public void compensate() {
        List<StockTxRecordEntity> pendingRecords = stockTxRecordRepository.findPendingCompensation(BATCH_SIZE);
        for (StockTxRecordEntity record : pendingRecords) {
            if (!claim(record)) {
                continue;
            }
            processCompensation(record);
        }

        List<StockTxRecordEntity> failedRestores = stockTxRecordRepository.findFailedRestores(BATCH_SIZE);
        for (StockTxRecordEntity record : failedRestores) {
            if (!claim(record)) {
                continue;
            }
            retryRestore(record);
        }
    }

    private boolean claim(StockTxRecordEntity record) {
        LocalDateTime leaseUntil = DateTimeUtils.nowUtc().plusSeconds(CLAIM_LEASE_SEC);
        int claimed = stockTxRecordRepository.claimForCompensation(
                record.getStockTxId(), record.getPhase(), leaseUntil);
        if (claimed == 0) {
            log.info("StockCompensationWorker.claim.skipped",
                    "本筆已被另一個 pod 認領，skip phase=" + record.getPhase(),
                    "stockTxId", record.getStockTxId());
            return false;
        }
        return true;
    }

    private void processCompensation(StockTxRecordEntity record) {
        if (record.getRetryCount() >= MAX_RETRY_COUNT) {
            stockTxRecordRepository.markManualIntervention(
                    record.getStockTxId(), record.getPhase());
            log.info("StockCompensationWorker.manualIntervention",
                    "超過最大重試次數，轉人工處理: " + record.getPhase(),
                    "stockTxId", record.getStockTxId());
            return;
        }

        log.info("StockCompensationWorker.process.start", "處理庫存補償",
                "stockTxId", record.getStockTxId());

        List<StockItem> items = parsePayload(record.getPayloadSnapshot());
        if (items.isEmpty()) {
            log.error("StockCompensationWorker.process.emptyPayload", "payload 為空或無法解析，轉人工處理",
                    "stockTxId", record.getStockTxId());
            stockTxRecordRepository.markManualIntervention(
                    record.getStockTxId(), record.getPhase());
            return;
        }

        try {
            StockOperationResponse response = productGrpcClient.restoreStock(record.getStockTxId(), items);

            boolean restored = StockOperationStatus.SUCCESS.value().equals(response.getStatus())
                    || StockOperationStatus.ALREADY_APPLIED.value().equals(response.getStatus());
            boolean noop = StockOperationStatus.NOOP_NOT_FOUND.value().equals(response.getStatus());

            if (restored || noop) {
                if (restored) {
                    stockTxRecordRepository.insertRestoreIfAbsent(record.getStockTxId(), record.getOrderNo(),
                            OrderConstants.STOCK_TX_PHASE_RESTORE, OrderConstants.STOCK_TX_STATUS_SUCCESS, "{}");
                }

                stockTxRecordRepository.updateStatus(record.getStockTxId(),
                        OrderConstants.STOCK_TX_PHASE_DEDUCT, OrderConstants.STOCK_TX_STATUS_COMPENSATED);

                log.info("StockCompensationWorker.process.success",
                        "庫存補償成功 restoreStatus=" + response.getStatus(),
                        "stockTxId", record.getStockTxId());
            } else {
                int retryDelay = calculateRetryDelay(record.getRetryCount());
                stockTxRecordRepository.updateFailed(record.getStockTxId(),
                        OrderConstants.STOCK_TX_PHASE_DEDUCT,
                        OrderConstants.STOCK_TX_STATUS_FAILED, "RestoreStock 回傳: " + response.getStatus(), retryDelay);
            }
        } catch (Exception e) {
            log.error("StockCompensationWorker.process.error", "庫存補償 gRPC 失敗", e);
            int retryDelay = calculateRetryDelay(record.getRetryCount());
            stockTxRecordRepository.updateFailed(record.getStockTxId(),
                    OrderConstants.STOCK_TX_PHASE_DEDUCT,
                    OrderConstants.STOCK_TX_STATUS_FAILED, e.getMessage(), retryDelay);
        }
    }

    private void retryRestore(StockTxRecordEntity record) {
        if (record.getRetryCount() >= MAX_RETRY_COUNT) {
            stockTxRecordRepository.markManualIntervention(
                    record.getStockTxId(), record.getPhase());
            log.info("StockCompensationWorker.manualIntervention",
                    "超過最大重試次數，轉人工處理: " + record.getPhase(),
                    "stockTxId", record.getStockTxId());
            return;
        }

        log.info("StockCompensationWorker.retryRestore.start", "重試庫存歸還",
                "stockTxId", record.getStockTxId());

        StockTxRecordEntity deductRecord = stockTxRecordRepository.findByStockTxIdAndPhase(
                record.getStockTxId(), OrderConstants.STOCK_TX_PHASE_DEDUCT);
        if (deductRecord == null) {
            log.error("StockCompensationWorker.retryRestore.noOriginal", "找不到原始扣減記錄");
            return;
        }

        List<StockItem> items = parsePayload(deductRecord.getPayloadSnapshot());
        if (items.isEmpty()) {
            log.error("StockCompensationWorker.retryRestore.emptyPayload", "原始扣減記錄的 payload 為空或無法解析，轉人工處理",
                    "stockTxId", record.getStockTxId());
            stockTxRecordRepository.markManualIntervention(
                    record.getStockTxId(), record.getPhase());
            return;
        }
        try {
            StockOperationResponse response = productGrpcClient.restoreStock(record.getStockTxId(), items);
            if (StockOperationStatus.SUCCESS.value().equals(response.getStatus())
                    || StockOperationStatus.ALREADY_APPLIED.value().equals(response.getStatus())
                    || StockOperationStatus.NOOP_NOT_FOUND.value().equals(response.getStatus())) {
                stockTxRecordRepository.updateFailed(record.getStockTxId(),
                        OrderConstants.STOCK_TX_PHASE_RESTORE,
                        OrderConstants.STOCK_TX_STATUS_SUCCESS, null, 0);
                log.info("StockCompensationWorker.retryRestore.success", "重試歸還成功");
            } else {
                int retryDelay = calculateRetryDelay(record.getRetryCount());
                stockTxRecordRepository.updateFailed(record.getStockTxId(),
                        OrderConstants.STOCK_TX_PHASE_RESTORE,
                        OrderConstants.STOCK_TX_STATUS_FAILED, "回傳: " + response.getStatus(), retryDelay);
            }
        } catch (Exception e) {
            log.error("StockCompensationWorker.retryRestore.error", "重試歸還失敗", e);
            int retryDelay = calculateRetryDelay(record.getRetryCount());
            stockTxRecordRepository.updateFailed(record.getStockTxId(),
                    OrderConstants.STOCK_TX_PHASE_RESTORE,
                    OrderConstants.STOCK_TX_STATUS_FAILED, e.getMessage(), retryDelay);
        }
    }

    private List<StockItem> parsePayload(String json) {
        try {
            JsonNode items = MAPPER.readTree(json);
            return java.util.stream.StreamSupport.stream(items.spliterator(), false)
                    .map(node -> StockItem.newBuilder()
                            .setSkuId(java.util.UUID.fromString(node.path("skuId").asText()).toString())
                            .setQuantity(String.valueOf(node.path("quantity").asInt()))
                            .build())
                    .toList();
        } catch (JsonProcessingException | IllegalArgumentException e) {
            log.error("StockCompensationWorker.parsePayload.error", "解析 payload 失敗", e);
            return List.of();
        }
    }

    private int calculateRetryDelay(int retryCount) {
        return Math.min(60 * (1 << Math.min(retryCount, 6)), 3600);
    }
}
