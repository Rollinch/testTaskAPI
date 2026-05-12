FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go env -w GOPROXY=https://proxy.golang.org,direct
COPY . .
RUN go build -o /out/api ./cmd/api
RUN go install github.com/pressly/goose/v3/cmd/goose@v3.24.1

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata bash
WORKDIR /app
COPY --from=build /out/api /app/api
COPY --from=build /go/bin/goose /usr/local/bin/goose
COPY migrations /app/migrations
EXPOSE 8080
ENV HTTP_ADDR=:8080
CMD ["sh", "-c", "goose -dir /app/migrations postgres \"$DB_DSN\" up && /app/api"]
