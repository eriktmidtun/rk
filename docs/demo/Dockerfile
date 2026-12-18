# Records the GIFs in docs/demo from their tapes. Run docs/demo/record.sh; see CONTRIBUTING.md.
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /rk ./cmd/rk && CGO_ENABLED=0 go build -o /captions ./docs/demo/captions

FROM ghcr.io/charmbracelet/vhs
RUN apt-get update && apt-get install -y --no-install-recommends git fish \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /rk /captions /usr/local/bin/
COPY kits /opt/rk/kits
COPY docs/demo/sbx /usr/local/bin/sbx
COPY docs/demo/setup.sh docs/demo/setup.fish docs/demo/render.sh docs/demo/catalogs-setup.sh docs/demo/catalogs-change.sh /opt/rk/
