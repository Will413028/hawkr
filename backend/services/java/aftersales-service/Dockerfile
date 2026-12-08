
FROM eclipse-temurin:21-jre-alpine@sha256:974b08960c5d96694c780e65b2d5705268ab1e1ca1a0dd0caf4ba6c3fe34d699 AS extractor
WORKDIR /extract
COPY services/java/aftersales-service/target/*.jar app.jar
RUN java -Djarmode=layertools -jar app.jar extract && rm app.jar

FROM eclipse-temurin:21-jre-alpine@sha256:974b08960c5d96694c780e65b2d5705268ab1e1ca1a0dd0caf4ba6c3fe34d699

LABEL maintainer="Hawkr Team"
LABEL service="aftersales-service"

RUN addgroup -S hawkr && adduser -S hawkr -G hawkr
WORKDIR /app

COPY --chown=hawkr:hawkr --from=extractor /extract/dependencies/ ./
COPY --chown=hawkr:hawkr --from=extractor /extract/spring-boot-loader/ ./
COPY --chown=hawkr:hawkr --from=extractor /extract/snapshot-dependencies/ ./
COPY --chown=hawkr:hawkr --from=extractor /extract/application/ ./
USER hawkr

ENV JAVA_OPTS="-Xms256m -Xmx512m -XX:+UseG1GC -XX:MaxGCPauseMillis=100"
ENV SERVER_PORT=9922
ENV GRPC_PORT=9923

HEALTHCHECK --interval=30s --timeout=10s --start-period=60s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:${SERVER_PORT}/actuator/health || exit 1

EXPOSE ${SERVER_PORT} ${GRPC_PORT}
ENTRYPOINT ["sh", "-c", "exec java ${JAVA_OPTS} org.springframework.boot.loader.launch.JarLauncher"]
