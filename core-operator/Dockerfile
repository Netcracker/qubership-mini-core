FROM --platform=$BUILDPLATFORM maven:3.9.9-eclipse-temurin-21 AS build
ARG TESTCONTAINERS_KUBERNETES_IMAGE_REGISTRY
WORKDIR /src
COPY . .
RUN --mount=type=secret,id=test_docker_config,required=true \
    --mount=type=secret,id=maven_settings,target=/root/.m2/settings.xml \
    --mount=type=cache,target=/root/.m2/repository,sharing=locked \
    set -eu; \
    umask 077; \
    docker_certificates=$(mktemp -d); \
    trap 'rm -rf "$docker_certificates"' EXIT HUP INT TERM; \
    tar -xf /run/secrets/test_docker_config -C "$docker_certificates"; \
    . "$docker_certificates/environment.sh"; \
    export DOCKER_CERT_PATH="$docker_certificates"; \
    mvn --batch-mode --no-transfer-progress --update-snapshots clean verify; \
    mkdir -p /reports; \
    find . -path '*/target/surefire-reports/*' -type f -exec cp --parents '{}' /reports/ \;

FROM scratch AS artifact
COPY --from=build /reports/ /test-results/

FROM ghcr.io/netcracker/qubership-java-base:21-alpine-2.5.15@sha256:1686136b058ba54c38dfb9537eb0ac2d0d4ba8b29ccd96af5c25fa2c7c68d320 AS runtime
LABEL maintainer="qubership"
COPY --from=build --chown=10001:0 /src/service/target/quarkus-app/ /app/
EXPOSE 8080
WORKDIR /app
CMD ["/usr/bin/java", "-Xmx512m", "-jar", "/app/quarkus-run.jar"]
