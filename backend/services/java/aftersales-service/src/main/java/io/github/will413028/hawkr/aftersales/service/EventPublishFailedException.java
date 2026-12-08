package io.github.will413028.hawkr.aftersales.service;

public class EventPublishFailedException extends RuntimeException {
    public EventPublishFailedException(String eventType, String caseNo) {
        super("MQ event 發佈失敗，短 tx rollback 等待下一輪重試: eventType=" + eventType + ", caseNo=" + caseNo);
    }
}
