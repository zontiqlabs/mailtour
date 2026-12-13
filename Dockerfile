# Keep in sync with the go line in go.mod.
FROM golang:1.27.5 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/mailtour ./cmd/mailtour

FROM alpine:3.25.0
RUN addgroup -S -g 65532 mailtour && adduser -S -D -H -u 65532 -G mailtour mailtour
COPY --from=build /out/mailtour /usr/local/bin/mailtour
USER mailtour
EXPOSE 8080
ENTRYPOINT ["mailtour"]
