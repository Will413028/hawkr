package io.github.will413028.hawkr.order.entity;

public class StorePeriodOrderStatsResult {
    private long qualifyingOrders;
    private long distinctBuyers;
    private long revenue;

    public long getQualifyingOrders() { return qualifyingOrders; }
    public void setQualifyingOrders(long qualifyingOrders) { this.qualifyingOrders = qualifyingOrders; }

    public long getDistinctBuyers() { return distinctBuyers; }
    public void setDistinctBuyers(long distinctBuyers) { this.distinctBuyers = distinctBuyers; }

    public long getRevenue() { return revenue; }
    public void setRevenue(long revenue) { this.revenue = revenue; }
}
