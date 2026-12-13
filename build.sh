#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$SCRIPT_DIR"
BIN_DIR="$ROOT_DIR/bin"
VENDOR_DIR="$ROOT_DIR/internal/web/assets/static/vendor"
HTMX_VERSION="4.0.2"
HTMX_BASE="https://cdn.jsdelivr.net/npm/htmx.org@${HTMX_VERSION}"
HTMX_DIR="$VENDOR_DIR/htmx"
# Extensions to vendor: each name is dist/ext/<name>.min.js upstream.
HTMX_EXTS=(hx-sse)
DATASTAR_VERSION="1.0.5"
DATASTAR_BASE="https://cdn.jsdelivr.net/gh/starfederation/datastar@v${DATASTAR_VERSION}"
DATASTAR_DIR="$VENDOR_DIR/datastar"
NORMALIZE_VERSION="3.0.1"
NORMALIZE_BASE="https://cdn.jsdelivr.net/npm/modern-normalize@${NORMALIZE_VERSION}"
CERT_DIR="$ROOT_DIR/certs"

function usage() {
  cat <<'EOF'
Usage: ./build.sh [options]

Options:
  -h, --help       Show this help text
  -H, --refresh-htmx       Download vendored htmx and its extensions
  -S, --refresh-datastar   Download vendored Datastar
  -N, --refresh-normalize  Download vendored modern-normalize.css
  -V, --refresh-vendor     All three refreshes
  -C, --certs              Make the local TLS certificate with mkcert
  -D, --develop    Build once, then run air
  -g, --generate   Run templ code generation
  -b, --build      Build the app binary
  -r, --run [ARGS] Run the app; everything after --run goes to it, so it must be last
  -t, --test [ARGS] Run go test; everything after --test goes to it (default ./...), so it must be last
  -R, --race       Run all tests with the race detector (needs a C toolchain)
  -c, --clean      Remove build artifacts

Flags only record what to do. The steps then run once each in one fixed
order, whatever order the flags are given in: clean, refresh, certs,
generate, test, race, build, then --develop or --run (one of them; they do not return).
A step switches on what it needs: --develop builds first, and a build,
test or run with no generated templates generates first.

Examples:
  ./build.sh --refresh-vendor --certs
  ./build.sh --generate --build
  ./build.sh --run
  ./build.sh --test -run 'TestX' ./cmd/app/
EOF
}

function check_available() {
  local name="$1"
  if ! command -v "$name" >/dev/null 2>&1; then
    echo "ERROR: required program missing: $name"
    exit 1
  fi
}

function has_generated_templates() {
  compgen -G "$ROOT_DIR/internal/web/pages/*_templ.go" >/dev/null
}

function ensure_go() {
  check_available go
}

# templ runs as a Go tool pinned by go.mod, so the generator always
# matches the templ runtime library; a templ on PATH may differ.
function ensure_templ() {
  ensure_go
  if ! (cd "$ROOT_DIR" && go tool -n templ >/dev/null 2>&1); then
    echo "ERROR: templ is not a tool in go.mod; run: go get -tool github.com/a-h/templ/cmd/templ@latest"
    exit 1
  fi
}

function run_generate() {
  ensure_templ
  echo "==> Generating templ files ($(cd "$ROOT_DIR" && go tool templ version))"
  (cd "$ROOT_DIR" && go tool templ generate ./...)
}

function run_build() {
  ensure_go
  local bin_path
  bin_path="$(resolve_bin_path)"
  mkdir -p "$BIN_DIR"
  echo "==> Building static binary $bin_path"
  (cd "$ROOT_DIR" && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$bin_path" ./cmd/app)
}

function run_app() {
  ensure_go
  echo "==> Running app on https://127.0.0.1:8443/"
  (cd "$ROOT_DIR" && go run ./cmd/app "$@")
}

function run_tests() {
  ensure_go
  echo "==> Running tests"
  if [[ ${#TEST_ARGS[@]} -eq 0 ]]; then
    TEST_ARGS=(./...)
  fi
  (cd "$ROOT_DIR" && go test "${TEST_ARGS[@]}")
}

function run_race() {
  ensure_go
  echo "==> Running tests with the race detector"
  (cd "$ROOT_DIR" && CGO_ENABLED=1 go test -race -count=1 ./...)
}

function run_clean() {
  echo "==> Cleaning build artifacts"
  rm -rf "$BIN_DIR"
}

function ensure_air() {
  if command -v air >/dev/null 2>&1; then
    echo "air"
    return 0
  fi
  ensure_go
  echo "==> air not found; installing github.com/air-verse/air@latest" >&2
  (cd "$ROOT_DIR" && go install github.com/air-verse/air@latest)
  if command -v air >/dev/null 2>&1; then
    echo "air"
    return 0
  fi
  local gopath_bin
  gopath_bin="$(go env GOPATH)/bin/air"
  if [[ -x "$gopath_bin" ]]; then
    echo "$gopath_bin"
    return 0
  fi
  echo "ERROR: air installation completed, but binary not found on PATH or at $gopath_bin"
  exit 1
}

function resolve_bin_path() {
  ensure_go
  local goexe
  goexe="$(go env GOEXE)"
  printf '%s/app%s' "$BIN_DIR" "$goexe"
}

# run_develop runs air, which never returns. The build it needs is an
# implied step (DO_BUILD), and air itself is found or installed by the
# preflight before any slow step (AIR_CMD).
function run_develop() {
  echo "==> Starting air with $AIR_CMD"
  (cd "$ROOT_DIR" && CGO_ENABLED=0 "$AIR_CMD")
}

# fetch downloads URL to FILE, failing on any HTTP error.
function fetch() {
  mkdir -p "$(dirname "$2")"
  curl -fsSL "$1" -o "$2"
}

function run_refresh_htmx() {
  check_available curl
  echo "==> Downloading htmx $HTMX_VERSION"
  fetch "$HTMX_BASE/dist/htmx.min.js" "$HTMX_DIR/htmx.min.js"
  local ext
  for ext in "${HTMX_EXTS[@]}"; do
    fetch "$HTMX_BASE/dist/ext/$ext.min.js" "$HTMX_DIR/ext/$ext.min.js"
  done
  fetch "$HTMX_BASE/LICENSE" "$HTMX_DIR/LICENSE"
  printf '%s\n' "$HTMX_VERSION" > "$HTMX_DIR/htmx.version"
}

function run_refresh_datastar() {
  check_available curl
  echo "==> Downloading Datastar $DATASTAR_VERSION"
  fetch "$DATASTAR_BASE/bundles/datastar.js" "$DATASTAR_DIR/datastar.js"
  fetch "$DATASTAR_BASE/LICENSE.md" "$DATASTAR_DIR/LICENSE.md"
  printf '%s\n' "$DATASTAR_VERSION" > "$DATASTAR_DIR/datastar.version"
}

function run_refresh_normalize() {
  check_available curl
  echo "==> Downloading modern-normalize $NORMALIZE_VERSION"
  fetch "$NORMALIZE_BASE/modern-normalize.css" "$VENDOR_DIR/modern-normalize.css"
  fetch "$NORMALIZE_BASE/license" "$VENDOR_DIR/modern-normalize.LICENSE"
  printf '%s\n' "$NORMALIZE_VERSION" > "$VENDOR_DIR/modern-normalize.version"
}

function run_certs() {
  echo "==> Making the local TLS certificate"
  mkdir -p "$CERT_DIR"
  (cd "$ROOT_DIR" && mkcert -cert-file certs/lab.pem -key-file certs/lab-key.pem localhost 127.0.0.1 ::1)
}

# --- Parse: record what was asked for; run nothing. ---
DO_REFRESH_NORMALIZE=false
DO_REFRESH_HTMX=false
DO_REFRESH_DATASTAR=false
DO_CERTS=false
DO_RACE=false
TEST_ARGS=()
DO_DEVELOP=false
DO_GENERATE=false
DO_BUILD=false
DO_RUN=false
DO_TEST=false
DO_CLEAN=false
RUN_ARGS=()
AIR_CMD=""

if [[ $# -eq 0 ]]; then
  usage
  exit 0
fi

while [[ $# -gt 0 ]]; do
  case "$1" in
    -h|--help)
      usage
      exit 0
      ;;
    -H|--refresh-htmx)
      DO_REFRESH_HTMX=true
      shift
      ;;
    -S|--refresh-datastar)
      DO_REFRESH_DATASTAR=true
      shift
      ;;
    -V|--refresh-vendor)
      DO_REFRESH_HTMX=true
      DO_REFRESH_DATASTAR=true
      DO_REFRESH_NORMALIZE=true
      shift
      ;;
    -C|--certs)
      DO_CERTS=true
      shift
      ;;
    -R|--race)
      DO_RACE=true
      shift
      ;;
    -N|--refresh-normalize)
      DO_REFRESH_NORMALIZE=true
      shift
      ;;
    -D|--develop)
      DO_DEVELOP=true
      shift
      ;;
    -g|--generate)
      DO_GENERATE=true
      shift
      ;;
    -b|--build)
      DO_BUILD=true
      shift
      ;;
    -r|--run)
      DO_RUN=true
      shift
      RUN_ARGS=("$@") # the rest of the command line goes to the app
      break
      ;;
    -t|--test)
      DO_TEST=true
      shift
      TEST_ARGS=("$@") # the rest of the command line goes to go test
      break
      ;;
    -c|--clean)
      DO_CLEAN=true
      shift
      ;;
    *)
      echo "ERROR: unknown argument: $1"
      echo
      usage
      exit 1
      ;;
  esac
done

# --- Implied steps: a step switches on what it needs; no step calls another. ---
if [[ "$DO_DEVELOP" == "true" ]]; then
  DO_BUILD=true
fi
if [[ "$DO_BUILD" == "true" || "$DO_TEST" == "true" || "$DO_RACE" == "true" || "$DO_RUN" == "true" ]] && ! has_generated_templates; then
  echo "==> No generated templ files found; generating first"
  DO_GENERATE=true
fi
if [[ "$DO_DEVELOP" == "true" && "$DO_RUN" == "true" ]]; then
  echo "ERROR: --develop and --run both run the app and do not return; pick one"
  exit 1
fi

# --- Run: each requested step once, in this order. ---
# Preflight: mkcert before any slow step; find or install air before any slow step, so a host that
# cannot develop fails first.
if [[ "$DO_CERTS" == "true" ]]; then
  check_available mkcert
fi
if [[ "$DO_DEVELOP" == "true" ]]; then
  AIR_CMD="$(ensure_air | tail -n 1)"
fi

if [[ "$DO_CLEAN" == "true" ]]; then
  run_clean
fi

if [[ "$DO_REFRESH_HTMX" == "true" ]]; then
  run_refresh_htmx
fi

if [[ "$DO_REFRESH_NORMALIZE" == "true" ]]; then
  run_refresh_normalize
fi

if [[ "$DO_REFRESH_DATASTAR" == "true" ]]; then
  run_refresh_datastar
fi

if [[ "$DO_CERTS" == "true" ]]; then
  run_certs
fi

if [[ "$DO_GENERATE" == "true" ]]; then
  run_generate
fi

# Tests before the build: a failure stops the run before the slow steps.
if [[ "$DO_TEST" == "true" ]]; then
  run_tests
fi

if [[ "$DO_RACE" == "true" ]]; then
  run_race
fi

if [[ "$DO_BUILD" == "true" ]]; then
  run_build
fi

# Last: these run the app and do not return.
if [[ "$DO_DEVELOP" == "true" ]]; then
  run_develop
fi

if [[ "$DO_RUN" == "true" ]]; then
  run_app "${RUN_ARGS[@]}"
fi
