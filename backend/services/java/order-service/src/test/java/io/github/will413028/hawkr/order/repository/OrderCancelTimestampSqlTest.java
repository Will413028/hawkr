package io.github.will413028.hawkr.order.repository;

import org.apache.ibatis.annotations.Update;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

import java.io.IOException;
import java.io.UncheckedIOException;
import java.lang.reflect.Method;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.stream.Stream;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.fail;

class OrderCancelTimestampSqlTest {
    private static final String CANCELLED_AT_STAMP = "cancelled_at = NOW()";

    private static final Pattern CANCEL_AUDIT_COLUMN =
            Pattern.compile("cancel_(reason|remark|by_role)\\s*=");

    private static final Pattern STATUS_WRITE =
            Pattern.compile("(?<![_a-zA-Z])status\\s*=");

    private static final Map<String, Boolean> STATUS_WRITERS = new LinkedHashMap<>();

    static {
        STATUS_WRITERS.put("updatePaymentConfirmed", false);
        STATUS_WRITERS.put("updateStatusIfMatchAny", false);
        STATUS_WRITERS.put("applyPartialRefundByStatus", false);
        STATUS_WRITERS.put("updateOrderDelivered", false);
        STATUS_WRITERS.put("completeDeliveredOrderByStatus", false);
        STATUS_WRITERS.put("cancelOrderInternalCas", true);
        STATUS_WRITERS.put("cancelOrderByBuyerCas", true);
        STATUS_WRITERS.put("cancelOrderByPaymentExpireCas", true);
    }

    @Test
    @DisplayName("錨 1：任何寫取消稽核欄的 SQL 都必須同句寫 cancelled_at")
    void everyCancelAuditWriteAlsoStampsCancelledAt() {
        Map<String, String> setClauses = updateSetClauses();

        List<String> cancelWrites = setClauses.entrySet().stream()
                .filter(e -> CANCEL_AUDIT_COLUMN.matcher(e.getValue()).find())
                .map(Map.Entry::getKey)
                .toList();

        assertThat(cancelWrites)
                .as("取消稽核欄的寫入點消失＝這個錨失效了，不是通過")
                .isNotEmpty();

        for (String method : cancelWrites) {
            assertThat(setClauses.get(method))
                    .as("%s 寫了取消稽核欄卻沒寫 %s ⇒ 該路徑的訂單永遠沒有結案時間（靜默）",
                            method, CANCELLED_AT_STAMP)
                    .contains(CANCELLED_AT_STAMP);
        }
    }

    @Test
    @DisplayName("錨 2：寫 status 的 @Update 集合＝名冊，且取消者才寫 cancelled_at")
    void statusWritersMatchRosterAndOnlyCancelStamps() {
        Map<String, String> setClauses = updateSetClauses();

        Map<String, String> actual = new TreeMap<>();
        setClauses.forEach((method, set) -> {
            if (STATUS_WRITE.matcher(set).find()) {
                actual.put(method, set);
            }
        });

        assertThat(actual.keySet())
                .as("名冊與實際不符：新增了狀態寫入者就必須在 STATUS_WRITERS 標明是不是取消；"
                        + "是取消就要補 %s", CANCELLED_AT_STAMP)
                .containsExactlyInAnyOrderElementsOf(STATUS_WRITERS.keySet());

        actual.forEach((method, set) -> {
            if (STATUS_WRITERS.get(method)) {
                assertThat(set)
                        .as("%s 標為取消路徑，必須寫 %s", method, CANCELLED_AT_STAMP)
                        .contains(CANCELLED_AT_STAMP);
            } else {
                assertThat(set)
                        .as("%s 不是取消路徑，不得寫 cancelled_at（會讓未取消的訂單帶取消時間）", method)
                        .doesNotContain("cancelled_at");
            }
        });
    }

    @Test
    @DisplayName("錨 3：orders 的寫入只准經 OrderRepository 的具名 SQL，不得全欄覆寫")
    void ordersAreOnlyWrittenThroughNamedSqlInOrderRepository() {
        Path mainSources = Path.of("src", "main", "java");
        assertThat(mainSources)
                .as("找不到 src/main/java ⇒ 這支測試什麼都沒掃到，綠燈是假的")
                .isDirectory();

        Pattern updateOrders = Pattern.compile("UPDATE\\s+orders\\b");
        Pattern fullRowUpdate = Pattern.compile("updateById\\s*\\(|LambdaUpdateWrapper|UpdateWrapper");

        int scanned = 0;
        try (Stream<Path> files = Files.walk(mainSources)) {
            for (Path file : files.filter(p -> p.toString().endsWith(".java")).toList()) {
                String code = stripComments(Files.readString(file, StandardCharsets.UTF_8));
                scanned++;

                if (!file.endsWith(Path.of("repository", "OrderRepository.java"))
                        && updateOrders.matcher(code).find()) {
                    fail("%s 直接寫 orders 表 ⇒ 取消路徑可能繞過 OrderRepository，"
                            + "錨 1／2 掃不到它。請把 SQL 收回 OrderRepository", file);
                }
                Matcher fullRow = fullRowUpdate.matcher(code);
                if (fullRow.find()) {
                    fail("%s 使用 %s ⇒ 可在沒有任何 SQL 字面值的情況下改掉 status（全欄覆寫），"
                            + "本 repo 一律用具名 UPDATE", file, fullRow.group());
                }
            }
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }

        assertThat(scanned)
                .as("掃到的檔案數異常偏低 ⇒ 路徑錯了，綠燈是假的")
                .isGreaterThan(50);
    }

    @Test
    @DisplayName("錨 4：total_actual_amount 建單後 write-once（責任判定預覽的架構前提）")
    void totalActualAmountIsNeverUpdatedAfterInsert() {
        Path repository = Path.of("src", "main", "java", "io", "github", "will413028",
                "hawkr", "order", "repository", "OrderRepository.java");
        assertThat(repository)
                .as("找不到 OrderRepository.java ⇒ 這支測試什麼都沒掃到，綠燈是假的")
                .isRegularFile();

        String code;
        try {
            code = stripComments(Files.readString(repository, StandardCharsets.UTF_8));
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }

        Matcher m = Pattern.compile("UPDATE\\s+orders\\b(.*?)\\bWHERE\\b",
                Pattern.DOTALL | Pattern.CASE_INSENSITIVE).matcher(code);
        int updates = 0;
        while (m.find()) {
            updates++;
            String setClause = m.group(1);
            assertThat(setClause)
                    .as("🔴 第 %d 句 UPDATE orders 把 total_actual_amount 放進 SET。"
                            + "它是責任判定影響預覽（payment-service）、賣家取消退款金額、"
                            + "以及 58 號發票 I1 不變式的共同權威——"
                            + "一旦它會變，那三處的「交易外讀→交易內重算」全部出現 TOCTOU 窗口，"
                            + "而已開出的 AMEGO 發票無法撤回。"
                            + "真要新增可變金額，請先回到 03 §2.5 與 58 §I1 收斂契約。", updates)
                    .doesNotContain("total_actual_amount");
        }

        assertThat(updates)
                .as("抓到的 UPDATE orders 句數異常偏低 ⇒ regex 落空，綠燈是假的")
                .isGreaterThan(10);
        assertThat(code)
                .as("量測本身失效：連 refund_total_amount 都抓不到 ⇒ 掃描範圍或剝註解壞了")
                .contains("refund_total_amount");
    }

    private static Map<String, String> updateSetClauses() {
        Map<String, String> result = new TreeMap<>();
        for (Method method : OrderRepository.class.getDeclaredMethods()) {
            Update update = method.getAnnotation(Update.class);
            if (update == null) {
                continue;
            }
            String sql = String.join(" ", update.value()).replaceAll("\\s+", " ").trim();
            int set = sql.indexOf("SET ");
            if (set < 0) {
                fail("%s 的 @Update 沒有 SET 子句，解析假設已不成立", method.getName());
            }
            int where = sql.indexOf(" WHERE ", set);
            result.put(method.getName(),
                    where > set ? sql.substring(set, where) : sql.substring(set));
        }
        assertThat(result)
                .as("OrderRepository 一個 @Update 都沒掃到 ⇒ 解析壞了，綠燈是假的")
                .isNotEmpty();
        return result;
    }

    private static String stripComments(String code) {
        return code.replaceAll("(?s)/\\*.*?\\*/", " ").replaceAll("(?m)//.*$", " ");
    }
}
