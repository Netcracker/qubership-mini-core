# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.27.4@sha256:5f1b98fa02fe396ebce2a0227a0e08309e11792915b9dd2e1f71053d7e7e6666 AS build
ARG TARGETOS
ARG TARGETARCH
ARG SOURCE_DIR=.
# Private entrypoints are included only when explicitly supplied by the caller.
ARG BOOTSTRAP_DIR=
ARG GOPROXY=https://proxy.golang.org,direct
ARG GOSUMDB=sum.golang.org
ENV CGO_ENABLED=0 GOTOOLCHAIN=local GONOPROXY=none \
    GOMAXPROCS=2 GOMEMLIMIT=1GiB GOFLAGS=-p=2
WORKDIR /src/${SOURCE_DIR}
COPY ${SOURCE_DIR}/ ./
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,id=control-plane-go-build,target=/root/.cache/go-build \
    bash .docker/test.sh
RUN --mount=type=bind,target=/build-context \
    --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,id=control-plane-go-build,target=/root/.cache/go-build \
    bash .docker/build.sh

FROM scratch AS artifact
COPY --from=build /reports/ /test-results/

FROM ghcr.io/netcracker/qubership-core-base:alpine-2.5.13@sha256:891386ea91d90a1376e12f30b458fc23eb9793afd35f82817c90e4911cddd633 AS run
WORKDIR /app
COPY --from=build --chown=10001:0 /out/ /app/
USER 10001
EXPOSE 8080 8443 15010
CMD ["/app/control-plane"]
