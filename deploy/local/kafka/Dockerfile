FROM golang:1.27.4-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/kafka-init ./cmd/kafka-init
RUN CGO_ENABLED=0 go build -p=2 -trimpath -ldflags="-s -w" -o /out/kafka-init ./cmd/kafka-init

FROM scratch
COPY --from=build /out/kafka-init /kafka-init
USER 10001:10001
ENTRYPOINT ["/kafka-init"]
