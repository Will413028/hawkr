package io.github.will413028.hawkr.aftersales.config;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.yaml.snakeyaml.Yaml;

import java.io.InputStream;
import java.lang.reflect.Field;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

import static org.junit.jupiter.api.Assertions.assertTrue;

class AfterSalesPropertiesBindingTest {
    private static String norm(String s) {
        return s.replace("-", "").replace("_", "").toLowerCase();
    }

    private static Map<String, Field> fieldsOf(Class<?> type) {
        Map<String, Field> m = new HashMap<>();
        for (Field f : type.getDeclaredFields()) {
            if (!f.isSynthetic()) {
                m.put(norm(f.getName()), f);
            }
        }
        return m;
    }

    @Test
    @DisplayName("application.yml 的 aftersales.* 每個 key（含第二層）都必須綁得上欄位")
    @SuppressWarnings("unchecked")
    void everyYamlKeyBindsToAField() throws Exception {
        Map<String, Object> aftersales = new HashMap<>();
        try (InputStream in = getClass().getResourceAsStream("/application.yml")) {
            assertTrue(in != null, "讀不到 application.yml——測試本身失效了，不是設定沒問題");
            for (Object doc : new Yaml().loadAll(in)) {
                if (doc instanceof Map<?, ?> m && m.get("aftersales") instanceof Map<?, ?> a) {
                    aftersales.putAll((Map<String, Object>) a);
                }
            }
        }
        assertTrue(aftersales.size() >= 3,
                "aftersales.* 只讀到 " + aftersales.size() + " 個 key，查詢本身可疑");

        Map<String, Field> top = fieldsOf(AfterSalesProperties.class);
        List<String> unbound = new ArrayList<>();
        for (Map.Entry<String, Object> e : aftersales.entrySet()) {
            Field f = top.get(norm(e.getKey()));
            if (f == null) {
                unbound.add("aftersales." + e.getKey());
                continue;
            }
            if (e.getValue() instanceof Map<?, ?> sub) {
                Map<String, Field> inner = fieldsOf(f.getType());
                for (Object k : sub.keySet()) {
                    if (inner.get(norm(String.valueOf(k))) == null) {
                        unbound.add("aftersales." + e.getKey() + "." + k);
                    }
                }
            }
        }
        assertTrue(unbound.isEmpty(),
                "這些 key 綁不上任何欄位，會靜默走 Java 預設：" + unbound
                        + "（Spring relaxed binding 只接受 kebab-case／camelCase／snake_case 的同名變體）");
    }
}
