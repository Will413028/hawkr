package io.github.will413028.hawkr.order.entity;

import java.time.LocalDateTime;
import java.util.List;

public class SellerOrderQuery {
    private long storeId;
    private long buyerId;
    private List<String> statusList;
    private String keywordPattern;
    private LocalDateTime dateFrom;
    private LocalDateTime dateTo;

    public SellerOrderQuery(long storeId, long buyerId, List<String> statusList,
                            String keywordPattern, LocalDateTime dateFrom, LocalDateTime dateTo) {
        this.storeId = storeId;
        this.buyerId = buyerId;
        this.statusList = statusList;
        this.keywordPattern = keywordPattern;
        this.dateFrom = dateFrom;
        this.dateTo = dateTo;
    }

    public long getStoreId() { return storeId; }
    public void setStoreId(long storeId) { this.storeId = storeId; }

    public long getBuyerId() { return buyerId; }
    public void setBuyerId(long buyerId) { this.buyerId = buyerId; }

    public List<String> getStatusList() { return statusList; }
    public void setStatusList(List<String> statusList) { this.statusList = statusList; }

    public String getKeywordPattern() { return keywordPattern; }
    public void setKeywordPattern(String keywordPattern) { this.keywordPattern = keywordPattern; }

    public LocalDateTime getDateFrom() { return dateFrom; }
    public void setDateFrom(LocalDateTime dateFrom) { this.dateFrom = dateFrom; }

    public LocalDateTime getDateTo() { return dateTo; }
    public void setDateTo(LocalDateTime dateTo) { this.dateTo = dateTo; }
}
