FROM golang:1.26-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/workergraph-server ./cmd/server
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/workergraph ./cmd/cli

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/workergraph-server /workergraph-server
COPY --from=builder /out/workergraph /workergraph
COPY workergraph.yaml /etc/workergraph/workergraph.yaml
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s CMD ["/workergraph-server", "-health"]
ENTRYPOINT ["/workergraph-server", "-config", "/etc/workergraph/workergraph.yaml"]
