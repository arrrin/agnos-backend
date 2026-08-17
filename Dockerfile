# --- build stage -------------------------------------------------------------
FROM golang:1.25-alpine AS builder

WORKDIR /src

# Dependencies first, so source-only changes reuse this layer.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# --- test stage --------------------------------------------------------------
# Built on demand with `docker build --target tester .`
FROM builder AS tester
RUN go vet ./... && go test ./... -cover

# --- runtime stage -----------------------------------------------------------
FROM alpine:3.20 AS runtime

# ca-certificates is required to call the HIS over HTTPS; tzdata keeps
# timestamps sane in logs.
RUN apk add --no-cache ca-certificates tzdata && \
    adduser -D -u 10001 appuser

WORKDIR /app
COPY --from=builder /out/api /app/api

USER appuser
EXPOSE 8080

ENTRYPOINT ["/app/api"]
