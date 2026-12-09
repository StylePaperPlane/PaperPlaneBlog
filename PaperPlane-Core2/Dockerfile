FROM golang:1.27.2-bookworm AS build
ENV GOTOOLCHAIN=local CGO_ENABLED=0
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN go build -trimpath -ldflags="-s -w -buildid=" -o /out/paperplane-core2 ./cmd/server \
    && go build -trimpath -ldflags="-s -w -buildid=" -o /out/reader-state ./cmd/reader-state \
    && mkdir -p /out/uploads /out/checkpoint /out/tmp && chown 10001:10001 /out/uploads /out/checkpoint && chmod 700 /out/checkpoint && chmod 1777 /out/tmp

FROM scratch
ARG COMMIT_SHA
LABEL org.opencontainers.image.revision=${COMMIT_SHA}
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/paperplane-core2 /app/paperplane-core2
COPY --from=build /out/reader-state /app/reader-state
COPY --from=build --chown=10001:10001 /out/uploads /data/uploads
COPY --from=build --chown=10001:10001 /out/checkpoint /data/reader-checkpoint
COPY --from=build --chown=10001:10001 /out/tmp /tmp
USER 10001:10001
ENV CORE_BIND=0.0.0.0:8080 CORE_UPLOAD_ROOT=/data/uploads
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --retries=10 CMD ["/app/paperplane-core2", "healthcheck"]
ENTRYPOINT ["/app/paperplane-core2"]
