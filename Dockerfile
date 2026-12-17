FROM golang:1.27.3-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal

RUN CGO_ENABLED=0 go build -trimpath -o /out/api ./cmd/api

FROM golang:1.27.3-alpine AS build-goose
RUN CGO_ENABLED=0 go install github.com/pressly/goose/v3/cmd/goose@v3.30.0

FROM alpine:3.22 AS runtime
RUN apk add --no-cache ca-certificates
WORKDIR /app
USER 65532:65532

FROM runtime AS migrate
COPY --from=build-goose /go/bin/goose /usr/local/bin/goose
COPY migrations ./migrations
ENTRYPOINT ["/usr/local/bin/goose"]
CMD ["up"]

FROM runtime AS api
USER root
RUN mkdir -p /app/attachments \
    && chown 65532:65532 /app/attachments \
    && chmod 0700 /app/attachments
USER 65532:65532
COPY --from=build /out/api /usr/local/bin/api
COPY web ./web
EXPOSE 8071
ENTRYPOINT ["/usr/local/bin/api"]
