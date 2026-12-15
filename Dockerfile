FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS base

FROM base AS build
WORKDIR /src
COPY go.mod *.go ./
COPY web ./web
RUN CGO_ENABLED=0 go test -buildvcs=false ./...
ARG TARGETARCH
RUN CGO_ENABLED=0 GOARCH=$TARGETARCH go build -buildvcs=false -trimpath -ldflags="-s -w" -o /modeldock .

FROM scratch AS runtime
COPY --from=base /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
USER 1000:1000
WORKDIR /models
ENV MODELDOCK_LISTEN=0.0.0.0 \
    MODELDOCK_PORT=8787 \
    MODELDOCK_DATA=/models \
    MODELDOCK_CHECK_INTERVAL=24h \
    MODELDOCK_PUBLIC_API=false \
    OLLAMA_URL="" \
    STRATA_URL=""
EXPOSE 8787
ENTRYPOINT ["/modeldock"]

# CI uses the verified release artifacts as the build context.
FROM runtime AS release
ARG TARGETARCH
COPY --chmod=0755 modeldock-linux-${TARGETARCH} /modeldock

FROM runtime AS local
COPY --from=build /modeldock /modeldock
