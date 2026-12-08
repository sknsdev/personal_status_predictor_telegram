# ---- сборка ----
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download || true
COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/psp-bot ./cmd/bot

# ---- рантайм ----
FROM alpine:3.21
RUN adduser -D -u 10001 psp && mkdir -p /state && chown psp:psp /state
COPY --from=build /out/psp-bot /usr/local/bin/psp-bot
USER psp
ENV PSP_STATE_PATH=/state/telegram_state.json
VOLUME /state
ENTRYPOINT ["psp-bot"]
