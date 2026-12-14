# Records docs/demo/demo.gif from demo.tape. Run docs/demo/record.sh; see CONTRIBUTING.md.
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /rk ./cmd/rk

FROM ghcr.io/charmbracelet/vhs
RUN apt-get update && apt-get install -y --no-install-recommends git \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /rk /usr/local/bin/rk
COPY kits /opt/rk/kits
COPY docs/demo/sbx /usr/local/bin/sbx
COPY docs/demo/setup.sh /opt/rk/setup.sh
