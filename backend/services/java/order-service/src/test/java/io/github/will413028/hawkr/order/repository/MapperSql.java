package io.github.will413028.hawkr.order.repository;

import org.apache.ibatis.annotations.Select;

import java.util.regex.Matcher;
import java.util.regex.Pattern;

final class MapperSql {
    private static final Pattern ORDER_BY =
            Pattern.compile("ORDER\\s+BY\\s+(.+?)(?:\\s+LIMIT\\b|$)", Pattern.CASE_INSENSITIVE);

    private MapperSql() {
    }

    static String select(Class<?> mapper, String method, Class<?>... paramTypes) {
        try {
            return flatten(mapper.getMethod(method, paramTypes).getAnnotation(Select.class).value());
        } catch (NoSuchMethodException e) {
            throw new AssertionError("mapper 方法簽章已變更：" + mapper.getSimpleName() + "#" + method, e);
        }
    }

    static String flatten(String[] value) {
        return String.join(" ", value)
                .replaceAll("</?script>", " ")
                .replaceAll("\\s+", " ")
                .trim();
    }

    static String orderByOf(String sql) {
        Matcher matcher = ORDER_BY.matcher(sql);
        return matcher.find() ? matcher.group(1).trim() : null;
    }

    static Pattern endsWith(String column) {
        return Pattern.compile("(?<![_a-zA-Z])" + Pattern.quote(column) + "(\\s+(ASC|DESC))?$",
                Pattern.CASE_INSENSITIVE);
    }
}
