package io.github.will413028.hawkr.common.obs.log;

import io.github.will413028.hawkr.common.obs.context.ObsKeys;
import io.github.will413028.hawkr.common.obs.util.Preconditions;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.slf4j.MDC;

public final class ObsLogger {
    private final Logger logger;
    private final String className;

    private ObsLogger(Logger logger, String className) {
        this.logger = logger;
        this.className = className;
    }

    public static ObsLogger forClass(Class<?> clazz) {
        return new ObsLogger(LoggerFactory.getLogger(clazz), clazz.getSimpleName());
    }

    public static ObsLogger forName(String name) {
        return new ObsLogger(LoggerFactory.getLogger(name), null);
    }

    private String getCallerMethodName() {
        StackTraceElement[] stack = Thread.currentThread().getStackTrace();
        if (stack.length > 4) {
            String methodName = stack[4].getMethodName();
            if (methodName != null && !methodName.startsWith("lambda$") && !methodName.contains("$")) {
                return methodName;
            }
        }
        return "";
    }

    private String buildEvent(String result) {
        String methodName = getCallerMethodName();

        StringBuilder sb = new StringBuilder();

        if (className != null && !className.isEmpty()) {
            sb.append(className);
        }

        if (!methodName.isEmpty()) {
            if (sb.length() > 0) sb.append(".");
            sb.append(methodName);
        }

        if (result != null && !result.isEmpty()) {
            if (sb.length() > 0) sb.append(".");
            sb.append(result);
        }

        return sb.length() > 0 ? sb.toString() : "unknown";
    }

    public void info(String result, String msg) {
        Preconditions.requireNonNull(result, "result must not be null");
        Preconditions.requireNonNull(msg, "msg must not be null");

        try {
            MDC.put(ObsKeys.EVENT, buildEvent(result));
            logger.info(msg);
        } finally {
            MDC.remove(ObsKeys.EVENT);
        }
    }

    public void info(String result, String msg, String bzCol, String bzValue) {
        Preconditions.requireNonNull(result, "result must not be null");
        Preconditions.requireNonNull(msg, "msg must not be null");
        Preconditions.requireNotBlank(bzCol, "bzCol must not be blank");

        try {
            MDC.put(ObsKeys.EVENT, buildEvent(result));
            if (bzValue != null) {
                MDC.put(bzCol, bzValue);
            }
            logger.info(msg);
        } finally {
            MDC.remove(ObsKeys.EVENT);
            MDC.remove(bzCol);
        }
    }

    public void warn(String result, String msg) {
        Preconditions.requireNonNull(result, "result must not be null");
        Preconditions.requireNonNull(msg, "msg must not be null");

        try {
            MDC.put(ObsKeys.EVENT, buildEvent(result));
            logger.warn(msg);
        } finally {
            MDC.remove(ObsKeys.EVENT);
        }
    }

    public void warn(String result, String msg, String bzCol, String bzValue) {
        Preconditions.requireNonNull(result, "result must not be null");
        Preconditions.requireNonNull(msg, "msg must not be null");
        Preconditions.requireNotBlank(bzCol, "bzCol must not be blank");

        try {
            MDC.put(ObsKeys.EVENT, buildEvent(result));
            if (bzValue != null) {
                MDC.put(bzCol, bzValue);
            }
            logger.warn(msg);
        } finally {
            MDC.remove(ObsKeys.EVENT);
            MDC.remove(bzCol);
        }
    }

    public void error(String result, String msg) {
        Preconditions.requireNonNull(result, "result must not be null");
        Preconditions.requireNonNull(msg, "msg must not be null");

        try {
            MDC.put(ObsKeys.EVENT, buildEvent(result));
            logger.error(msg);
        } finally {
            MDC.remove(ObsKeys.EVENT);
        }
    }

    public void error(String result, String msg, String bzCol, String bzValue) {
        Preconditions.requireNonNull(result, "result must not be null");
        Preconditions.requireNonNull(msg, "msg must not be null");
        Preconditions.requireNotBlank(bzCol, "bzCol must not be blank");

        try {
            MDC.put(ObsKeys.EVENT, buildEvent(result));
            if (bzValue != null) {
                MDC.put(bzCol, bzValue);
            }
            logger.error(msg);
        } finally {
            MDC.remove(ObsKeys.EVENT);
            MDC.remove(bzCol);
        }
    }

    public void error(String result, String msg, Throwable ex) {
        Preconditions.requireNonNull(result, "result must not be null");
        Preconditions.requireNonNull(msg, "msg must not be null");

        try {
            MDC.put(ObsKeys.EVENT, buildEvent(result));
            logger.error(msg, ex);
        } finally {
            MDC.remove(ObsKeys.EVENT);
        }
    }

    public void error(String result, String msg, String bzCol, String bzValue, Throwable ex) {
        Preconditions.requireNonNull(result, "result must not be null");
        Preconditions.requireNonNull(msg, "msg must not be null");
        Preconditions.requireNotBlank(bzCol, "bzCol must not be blank");

        try {
            MDC.put(ObsKeys.EVENT, buildEvent(result));
            if (bzValue != null) {
                MDC.put(bzCol, bzValue);
            }
            logger.error(msg, ex);
        } finally {
            MDC.remove(ObsKeys.EVENT);
            MDC.remove(bzCol);
        }
    }
}
