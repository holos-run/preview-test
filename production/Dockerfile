# The images that the tests of the platform's check of production run
# (.github/workflows/production-image.yaml). KIND makes each one different.
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go ./
COPY migrations migrations
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app .

FROM gcr.io/distroless/static-debian12:nonroot AS good
# A release of Debian from a time before its fixes.
FROM debian:12.5-slim AS old

ARG BASE=good
FROM ${BASE}
ARG KIND
LABEL run.holos.test.kind=${KIND}
COPY --from=build /app /app
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app"]
