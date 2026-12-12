# imdbctl as an MCP server over streamable HTTP.
#   docker run -e IMDBCTL_MCP_TOKEN=$(openssl rand -hex 24) -p 8814:8814 ghcr.io/orshih6/imdbctl
# Stateless: no account, no key, nothing written to disk.
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X github.com/orshih6/imdbctl/internal/cli.version=${VERSION}" \
    -o /out/imdbctl ./cmd/imdbctl

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/imdbctl /imdbctl
USER nonroot:nonroot
EXPOSE 8814
ENTRYPOINT ["/imdbctl"]
CMD ["mcp", "--http", ":8814"]
