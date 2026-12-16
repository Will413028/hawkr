package io.github.will413028.hawkr.order.repository;

import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.SelectProvider;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import java.io.IOException;
import java.lang.reflect.Method;
import java.net.URISyntaxException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.stream.Stream;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.fail;

class RepositoryOrderingSqlTest {
    private static final Map<Class<?>, String> DETERMINISM_KEY = new LinkedHashMap<>();

    static {
        DETERMINISM_KEY.put(OrderRepository.class, "id");
        DETERMINISM_KEY.put(OrderItemRepository.class, "id");
        DETERMINISM_KEY.put(OrderOutboxMapper.class, "id");
        DETERMINISM_KEY.put(RefundRequestRepository.class, "request_no");
        DETERMINISM_KEY.put(FinancialLogRepository.class, "log_id");
        DETERMINISM_KEY.put(PaymentEventDedupRepository.class, "transaction_id");
        DETERMINISM_KEY.put(AutoRefundTaskRepository.class, "task_id");
        DETERMINISM_KEY.put(CartCleanupRetryTaskRepository.class, "task_id");
        DETERMINISM_KEY.put(CouponConsumptionTaskRepository.class, "task_id");
        DETERMINISM_KEY.put(GrantPaymentTaskRepository.class, "task_id");
        DETERMINISM_KEY.put(StockTxRecordRepository.class, "stock_tx_id");
        DETERMINISM_KEY.put(OrderInvoiceSnapshotRepository.class, "snapshot_version");
    }

    private static final Map<String, String> KEY_OVERRIDE = Map.of(
            "OrderRepository#findBuyerMerchantSummaryByStatuses", "store_id",
            "OrderRepository#findTopSellersByRevenue", "store_id",
            "OrderRepository#findStoreOrderStats", "store_id");

    private static final Map<String, String> EXEMPT = Map.of(
            "OrderRepository#countMyOrdersGroupByStatus",
            "GROUP BY status 的筆數表，無 LIMIT；消費端（OrderGrpcService.getMyOrderStatusCounts）"
                    + "逐列 addCounts 並加總 total，前端依 status 取用對應筆數，位置無語意",

            "OrderRepository#findPendingPaymentOrderNosBySeller",
            "賣家停權批次取消的候選全集，無 LIMIT；SellerSuspendedConsumer 逐筆走 CAS 取消整個集合，"
                    + "每一筆都會被處理，先後不影響結果");

    @Test
    @DisplayName("錨 1：package 內每個 mapper 都登記了收尾鍵（新增 mapper 不得靜默逃過）")
    void everyMapperInPackageHasARegisteredDeterminismKey() {
        List<Class<?>> discovered = mapperInterfacesInPackage();

        assertThat(discovered)
                .as("走訪 code source 目錄一個 mapper 都沒掃到 ⇒ 掃描壞了，本檔全部的綠燈都是假的")
                .contains(OrderRepository.class);
        assertThat(discovered)
                .as("有 mapper 未登記收尾鍵：本檔無從判斷它的排序是否構成全序，等於不納管")
                .allMatch(DETERMINISM_KEY::containsKey);
        assertThat(DETERMINISM_KEY.keySet())
                .as("登記表有已不存在的 mapper ⇒ 名冊腐化")
                .allMatch(discovered::contains);
    }

    @Test
    @DisplayName("錨 2：取多列／帶 LIMIT 的 @Select 一律要有以該表唯一鍵收尾的 ORDER BY")
    void everyMultiRowSelectIsTotallyOrdered() {
        Map<String, String> selects = multiRowSelects();

        assertThat(selects)
                .as("一個取多列的 @Select 都沒掃到 ⇒ 解析壞了，綠燈是假的")
                .containsKey("OrderRepository#findSellerOrders");

        List<String> violations = new ArrayList<>();
        selects.forEach((key, sql) -> {
            if (EXEMPT.containsKey(key)) {
                return;
            }
            String orderBy = MapperSql.orderByOf(sql);
            if (orderBy == null) {
                violations.add(key + " 取多列卻沒有 ORDER BY（PostgreSQL 不保證順序）\n    SQL: " + sql);
                return;
            }
            String uniqueTail = uniqueTailOf(key);
            if (!MapperSql.endsWith(uniqueTail).matcher(orderBy).find()) {
                violations.add(key + " 的排序鍵沒有以唯一鍵 " + uniqueTail
                        + " 收尾 ⇒ 同鍵值的列之間仍然沒有順序\n    ORDER BY " + orderBy);
            }
        });

        if (!violations.isEmpty()) {
            fail("以下取多列的查詢沒有全序（分頁會漏列／重複列，列表會自己換順序）：%n%s%n%n"
                    + "判定為順序無語意時，請登記到本檔的 EXEMPT 並寫出理由（條件見該欄位註解）。",
                    String.join("\n", violations));
        }
    }

    @Test
    @DisplayName("錨 3：EXEMPT 名冊不得有殘留（豁免的方法必須還在、且真的是取多列的查詢）")
    void exemptionsStillPointAtRealMultiRowQueries() {
        Map<String, String> selects = multiRowSelects();

        assertThat(EXEMPT.keySet())
                .as("EXEMPT 列了已不存在或已不再取多列的方法 ⇒ 名冊腐化，"
                        + "下一支同名方法會直接繼承一個沒人重新判斷過的豁免")
                .allMatch(selects::containsKey);
    }

    @Test
    @DisplayName("錨 4：本 package 不得出現 @SelectProvider 或 XML mapper（本檔讀不到它們的 SQL）")
    void noSqlSourceEscapesThisRoster() {
        List<String> providers = new ArrayList<>();
        for (Class<?> mapper : mapperInterfacesInPackage()) {
            for (Method method : mapper.getDeclaredMethods()) {
                if (method.getAnnotation(SelectProvider.class) != null) {
                    providers.add(key(mapper, method));
                }
            }
        }
        assertThat(providers)
                .as("@SelectProvider 的 SQL 由 Java 方法動態組出，本檔的字面值解析看不到它 ⇒ 盲區。"
                        + "要用它就得同時擴充本檔的取 SQL 方式")
                .isEmpty();

        assertThat(getClass().getResource("/mapper"))
                .as("出現 XML mapper（application.yml 的 mapper-locations 指向 classpath:/mapper/**/*.xml）"
                        + "⇒ 那些 SQL 不在本檔的掃描範圍內")
                .isNull();
    }

    private static List<Class<?>> mapperInterfacesInPackage() {
        String packageName = OrderRepository.class.getPackageName();
        Path root;
        try {
            root = Path.of(OrderRepository.class.getProtectionDomain()
                    .getCodeSource().getLocation().toURI());
        } catch (URISyntaxException e) {
            throw new AssertionError("取不到 mapper 的 code source 位置", e);
        }
        Path packageDir = root.resolve(packageName.replace('.', '/'));
        assertThat(packageDir)
                .as("mapper package 目錄不存在，掃描不到任何東西")
                .exists();

        try (Stream<Path> files = Files.list(packageDir)) {
            List<Class<?>> result = new ArrayList<>();
            files.map(path -> path.getFileName().toString())
                    .filter(name -> name.endsWith(".class") && !name.contains("$"))
                    .map(name -> name.substring(0, name.length() - ".class".length()))
                    .sorted()
                    .forEach(simpleName -> {
                        try {
                            Class<?> type = Class.forName(packageName + "." + simpleName);
                            if (type.isInterface()) {
                                result.add(type);
                            }
                        } catch (ClassNotFoundException e) {
                            throw new AssertionError("class 檔存在但載不進來：" + simpleName, e);
                        }
                    });
            return result;
        } catch (IOException e) {
            throw new AssertionError("走訪 mapper package 目錄失敗：" + packageDir, e);
        }
    }

    private static Map<String, String> multiRowSelects() {
        Map<String, String> result = new TreeMap<>();
        for (Class<?> mapper : mapperInterfacesInPackage()) {
            for (Method method : mapper.getDeclaredMethods()) {
                Select select = method.getAnnotation(Select.class);
                if (select == null) {
                    continue;
                }
                String sql = MapperSql.flatten(select.value());
                if (List.class.isAssignableFrom(method.getReturnType())
                        || sql.toUpperCase().contains(" LIMIT ")) {
                    result.put(key(mapper, method), sql);
                }
            }
        }
        return result;
    }

    private static String key(Class<?> mapper, Method method) {
        return mapper.getSimpleName() + "#" + method.getName();
    }

    private static String uniqueTailOf(String key) {
        String override = KEY_OVERRIDE.get(key);
        if (override != null) {
            return override;
        }
        String mapperName = key.substring(0, key.indexOf('#'));
        return DETERMINISM_KEY.entrySet().stream()
                .filter(e -> e.getKey().getSimpleName().equals(mapperName))
                .map(Map.Entry::getValue)
                .findFirst()
                .orElseThrow(() -> new AssertionError("未登記收尾鍵的 mapper：" + mapperName));
    }

}
