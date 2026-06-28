# ---- Build Stage ----
FROM golang:1.21-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /fitfixtgbot .

# ---- Run Stage ----
FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Shanghai

COPY --from=builder /fitfixtgbot /usr/local/bin/fitfixtgbot

USER nobody
ENTRYPOINT ["/usr/local/bin/fitfixtgbot"]
