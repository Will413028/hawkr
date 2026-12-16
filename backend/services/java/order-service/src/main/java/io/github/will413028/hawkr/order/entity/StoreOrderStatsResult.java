package io.github.will413028.hawkr.order.entity;

public class StoreOrderStatsResult {
    private long storeId;
    private int distinctBuyers;
    private int qualifyingOrders;
    private int sellerCancelledOrders;

    public long getStoreId() { return storeId; }
    public void setStoreId(long storeId) { this.storeId = storeId; }

    public int getDistinctBuyers() { return distinctBuyers; }
    public void setDistinctBuyers(int distinctBuyers) { this.distinctBuyers = distinctBuyers; }

    public int getQualifyingOrders() { return qualifyingOrders; }
    public void setQualifyingOrders(int qualifyingOrders) { this.qualifyingOrders = qualifyingOrders; }

    public int getSellerCancelledOrders() { return sellerCancelledOrders; }
    public void setSellerCancelledOrders(int sellerCancelledOrders) { this.sellerCancelledOrders = sellerCancelledOrders; }
}
