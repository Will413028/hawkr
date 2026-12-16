package io.github.will413028.hawkr.order.constant;

import io.github.will413028.hawkr.common.utils.code.WorkerTaskStatus;
import io.github.will413028.hawkr.common.utils.code.StockTxPhase;
import io.github.will413028.hawkr.common.utils.code.StockTxStatus;

public final class OrderConstants {
    private OrderConstants() {}

    public static final String ORDER_NO_PREFIX = "ORD";

    public static final long CHECKOUT_SHIPPING_FEE = 0L;

    public static final String REFUND_REQUEST_NO_PREFIX = "RFD";

    public static final String REDIS_KEY_ORDER_SEQ = "order:seq:";

    public static final long REDIS_KEY_ORDER_SEQ_TTL_SECONDS = 172800L;

    public static final String REFUND_EXTERNAL_ID_PREFIX = "REFUND_";

    public static final String AUTO_REFUND_EXTERNAL_ID_PREFIX = "AUTO_REFUND_";

    public static final String TASK_STATUS_PENDING = WorkerTaskStatus.PENDING.value();
    public static final String TASK_STATUS_PROCESSING = WorkerTaskStatus.PROCESSING.value();
    public static final String TASK_STATUS_DONE = WorkerTaskStatus.DONE.value();
    public static final String TASK_STATUS_FAILED = WorkerTaskStatus.FAILED.value();
    public static final String TASK_STATUS_MANUAL_INTERVENTION = WorkerTaskStatus.MANUAL_INTERVENTION.value();

    public static final String STOCK_TX_PHASE_DEDUCT = StockTxPhase.DEDUCT.value();
    public static final String STOCK_TX_PHASE_RESTORE = StockTxPhase.RESTORE.value();

    public static final String STOCK_TX_STATUS_INIT = StockTxStatus.INIT.value();
    public static final String STOCK_TX_STATUS_SUCCESS = StockTxStatus.SUCCESS.value();
    public static final String STOCK_TX_STATUS_FAILED = StockTxStatus.FAILED.value();
    public static final String STOCK_TX_STATUS_MANUAL_INTERVENTION = StockTxStatus.MANUAL_INTERVENTION.value();
    public static final String STOCK_TX_STATUS_COMPENSATED = StockTxStatus.COMPENSATED.value();

    public static final int DEFAULT_MAX_RETRY_COUNT = 10;

    public static final String COUPON_TASK_TYPE_CONSUME = "CONSUME";
    public static final String COUPON_TASK_TYPE_RELEASE = "RELEASE";

    public static final String CONFIRM_TYPE_MANUAL = "MANUAL";

    public static final String CONFIRM_TYPE_AUTO = "AUTO";
}
