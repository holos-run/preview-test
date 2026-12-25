FROM golang:1.26 AS build
WORKDIR /src
COPY client/go.mod client/go.sum ./
RUN go mod download
COPY client/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app ./app && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /worker ./worker

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /app /worker /
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app"]
