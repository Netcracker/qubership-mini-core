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

WORKDIR /src/${SOURCE_DIR}/site-management-service
COPY ${SOURCE_DIR}/site-management-service/ .
# GitLab supplies temporary Docker client credentials for the PostgreSQL suite.
# Standalone Docker builds run the unit suite in short mode.
RUN --mount=type=secret,id=test_docker_config \
    --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,id=site-management-go-build,target=/root/.cache/go-build \
    set -e; \
    mkdir -p /reports; \
    test_options=(); \
    if [[ -f /run/secrets/test_docker_config ]]; then \
        umask 077; \
        docker_certificates=$(mktemp -d); \
        trap 'rm -rf "$docker_certificates"' EXIT; \
        tar -xf /run/secrets/test_docker_config -C "$docker_certificates"; \
        source "$docker_certificates/environment.sh"; \
        export DOCKER_CERT_PATH="$docker_certificates"; \
    elif [[ -n "$BOOTSTRAP_DIR" ]]; then \
        echo 'Docker test configuration is required for the GitLab build' >&2; exit 1; \
    else \
        test_options=(-short); \
    fi; \
    go test -mod=readonly -v -count=1 -timeout=15m -coverprofile=/reports/coverage.out "${test_options[@]}" ./... 2>&1 | tee /reports/unit-tests.log

RUN --mount=type=bind,target=/build-context \
    --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,id=site-management-go-build,target=/root/.cache/go-build \
    set -eu; \
    mkdir -p /out; \
    cp application.yaml docs/swagger.json docs/swagger.yaml /out/; \
    if [[ -n "$BOOTSTRAP_DIR" ]]; then \
        cp -a "/build-context/$BOOTSTRAP_DIR" /src/private; \
        cd /src/private; \
        go test -mod=readonly -v -count=1 -timeout=15m ./... 2>&1 | tee /reports/bootstrap-tests.log; \
        cp application.yaml policies.conf api-version-info.json /out/; \
    fi; \
    GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -mod=readonly -o /out/site-management .; \
    go version -m /out/site-management > /reports/build-info.txt; \
    chmod 555 /out/site-management; \
    chmod 444 /out/*.yaml /out/*.json; \
    if [[ -f /out/policies.conf ]]; then chmod 444 /out/policies.conf; fi

FROM scratch AS artifact
COPY --from=build /reports/ /test-results/

FROM ghcr.io/netcracker/qubership-core-base:alpine-2.5.13@sha256:891386ea91d90a1376e12f30b458fc23eb9793afd35f82817c90e4911cddd633 AS run
COPY --chown=10001:0 --from=build /out/ /app/
WORKDIR /app
CMD ["/app/site-management"]
