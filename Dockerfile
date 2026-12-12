# Build stage
FROM golang:1.27.3-trixie AS build

ENV GOTOOLCHAIN=local

WORKDIR /src

COPY go.mod go.sum ./

RUN go mod download && go mod verify

COPY cmd ./cmd
COPY internal ./internal
COPY configs ./configs

RUN CGO_ENABLED=0 go build \
    -mod=readonly \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/snackbox \
    ./cmd/snackbox \
    && mkdir -p /data \
    && touch /data/.keep

# Runtime stage
FROM scratch

COPY --from=build /out/snackbox /snackbox
COPY --from=build /src/configs /configs
COPY --from=build --chown=65532:65532 /data /data

USER 65532:65532

ENV PORT=8080 \
    DATA_DIR=/data \
    TICK_INTERVAL=2s \
    SCENARIO_FILE=/configs/scenario.json

EXPOSE 8080

ENTRYPOINT ["/snackbox"]
