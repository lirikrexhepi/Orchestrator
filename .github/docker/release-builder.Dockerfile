# Pre-warmed Go + Wails + NSIS cross-compile toolchain image for Orchestrator releases.
# Contains ONLY public open-source tooling and public Go modules from go.mod/go.sum.
# Rebuilt automatically by .github/workflows/builder-image.yml when go.mod/go.sum changes.

FROM golang:1.26.0-bookworm AS go-prep

ENV CGO_ENABLED=0 \
    GOPATH=/go \
    GOMODCACHE=/go/pkg/mod \
    GOCACHE=/cache/go-build

# Build Wails CLI v2.13.0 as a stripped static Linux binary.
RUN go install -trimpath -ldflags="-s -w" github.com/wailsapp/wails/v2/cmd/wails@v2.13.0 \
 && mv /go/bin/wails /usr/local/bin/wails

# Download all Go modules and pre-warm GOCACHE for windows/amd64 (exact Wails production flags)
# and linux/amd64 (unit tests), compiling heavy public deps (modernc.org/sqlite, goja, wails/v2, etc.) once.
WORKDIR /warm
COPY go.mod go.sum ./
RUN go mod download
RUN cat <<'EOF' > warm_windows.go
//go:build windows

package warm

import (
	_ "github.com/UserExistsError/conpty"
	_ "github.com/dop251/goja"
	_ "github.com/gorilla/websocket"
	_ "github.com/skip2/go-qrcode"
	_ "github.com/wailsapp/go-webview2/webviewloader"
	_ "github.com/wailsapp/wails/v2"
	_ "github.com/wailsapp/wails/v2/pkg/options"
	_ "github.com/wailsapp/wails/v2/pkg/options/assetserver"
	_ "github.com/wailsapp/wails/v2/pkg/options/windows"
	_ "github.com/wailsapp/wails/v2/pkg/runtime"
	_ "golang.org/x/sys/windows"
	_ "golang.org/x/sys/windows/registry"
	_ "modernc.org/sqlite"
)
EOF
RUN cat <<'EOF' > warm_linux.go
//go:build linux

package warm

import (
	_ "github.com/dop251/goja"
	_ "github.com/gorilla/websocket"
	_ "github.com/skip2/go-qrcode"
	_ "golang.org/x/sys/unix"
	_ "modernc.org/sqlite"
)
EOF
RUN GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -tags desktop,production . \
 && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false . \
 && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go test -c -o /dev/null . \
 && rm -rf /warm

FROM debian:bookworm-slim

RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      ca-certificates \
      git \
      jq \
      nsis \
 && rm -rf /var/lib/apt/lists/*

COPY --from=go-prep /usr/local/go /usr/local/go
RUN rm -rf /usr/local/go/test /usr/local/go/doc
COPY --from=go-prep /usr/local/bin/wails /usr/local/bin/wails
COPY --from=go-prep /go/pkg/mod /go/pkg/mod
COPY --from=go-prep /cache/go-build /cache/go-build

ENV PATH="/usr/local/go/bin:/usr/local/bin:${PATH}" \
    GOPATH="/go" \
    GOMODCACHE="/go/pkg/mod" \
    GOCACHE="/cache/go-build" \
    GOTOOLCHAIN="auto" \
    CGO_ENABLED="0"
