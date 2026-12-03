# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.27.4@sha256:5f1b98fa02fe396ebce2a0227a0e08309e11792915b9dd2e1f71053d7e7e6666 AS build

SHELL ["/bin/bash", "-o", "pipefail", "-c"]
ARG TARGETOS
ARG TARGETARCH
ARG SOURCE_DIR=.
ARG BOOTSTRAP_DIR=
ARG GOPROXY=https://proxy.golang.org,direct
ARG GOSUMDB=sum.golang.org
ENV CGO_ENABLED=0 GOTOOLCHAIN=local GOFLAGS=-p=2 GOMAXPROCS=2 GOMEMLIMIT=1GiB

WORKDIR /src/${SOURCE_DIR}/facade-operator-service
COPY ${SOURCE_DIR}/facade-operator-service/ .

RUN --mount=type=bind,target=/build-context \
    --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,id=facade-operator-go-build,target=/root/.cache/go-build \
    set -eu; \
    build_dir="$PWD"; \
    mkdir -p /out /reports; \
    cp application.yaml /out/; \
    cd /src; \
    service_dir="./${SOURCE_DIR}/facade-operator-service"; \
    go work init "$service_dir"; \
    set -- "$service_dir/..."; \
    if [[ -n "$BOOTSTRAP_DIR" ]]; then \
        cp -a "/build-context/$BOOTSTRAP_DIR" /src/private; \
        go work use ./private; \
        set -- "$@" ./private/...; \
        cp /src/private/application.yaml /src/private/policies.conf /out/; \
        build_dir=/src/private; \
    fi; \
    go test -mod=readonly -v -count=1 -timeout=15m \
        -coverprofile=/reports/coverage.out "$@" 2>&1 | tee /reports/tests.log; \
    cd "$build_dir"; \
    GOWORK=off GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
        go build -mod=readonly -o /out/facade-operator-service .; \
    go version -m /out/facade-operator-service > /reports/build-info.txt; \
    chmod 555 /out/facade-operator-service; \
    chmod 444 /out/*.yaml; \
    if [[ -f /out/policies.conf ]]; then chmod 444 /out/policies.conf; fi

FROM scratch AS artifact
COPY --from=build /reports/ /test-results/

FROM ghcr.io/netcracker/qubership-core-base:alpine-2.5.13@sha256:891386ea91d90a1376e12f30b458fc23eb9793afd35f82817c90e4911cddd633 AS run
EXPOSE 8080 15010
COPY --chown=10001:0 --from=build /out/ /app/
WORKDIR /app
CMD ["/app/facade-operator-service"]
