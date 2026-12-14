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
HTMX_EXTS=(hx-sse hx-live)
DATASTAR_VERSION="1.0.5"
DATASTAR_BASE="https://cdn.jsdelivr.net/gh/starfederation/datastar@v${DATASTAR_VERSION}"
DATASTAR_DIR="$VENDOR_DIR/datastar"
CHARTJS_VERSION="4.6.3"
CHARTJS_BASE="https://cdn.jsdelivr.net/npm/chart.js@${CHARTJS_VERSION}"
CHARTJS_DIR="$VENDOR_DIR/chartjs"
NORMALIZE_VERSION="3.0.1"
NORMALIZE_BASE="https://cdn.jsdelivr.net/npm/modern-normalize@${NORMALIZE_VERSION}"
TODOMVC_VERSION="2.4.3"
TODOMVC_BASE="https://cdn.jsdelivr.net/npm/todomvc-app-css@${TODOMVC_VERSION}"
TODOMVC_DIR="$VENDOR_DIR/todomvc"
CERT_DIR="$ROOT_DIR/certs"
SMOKE_LISTEN="127.0.0.1:8444"
SMOKE_BROWSER="/usr/bin/brave-origin" # set with --smoke-browser
SMOKE_WAIT=3 # seconds each comparison page runs before it is checked

function usage() {
  cat <<'EOF'
Usage: ./build.sh [options]

Options:
  -h, --help       Show this help text
  -H, --refresh-htmx       Download vendored htmx and its extensions
  -S, --refresh-datastar   Download vendored Datastar
  -N, --refresh-normalize  Download vendored modern-normalize.css
  -J, --refresh-chartjs    Download vendored Chart.js
  -M, --refresh-todomvc    Download vendored todomvc-app-css
  -V, --refresh-vendor     All five refreshes
  -C, --certs              Make the local TLS certificate with mkcert
  -D, --develop    Build once, then run air
  -g, --generate   Run templ code generation
  -b, --build      Build the app binary
  -r, --run [ARGS] Run the app; everything after --run goes to it, so it must be last
  -t, --test [ARGS] Run go test; everything after --test goes to it (default ./...), so it must be last
  -R, --race       Run all tests with the race detector (needs a C toolchain)
  -s, --smoke      Build, serve on 127.0.0.1:8444 and open every comparison page in
                   a headless browser with playwright-cli; fail on a console error or an
                   empty wire panel
      --smoke-browser PATH  The Chromium-family browser --smoke drives
                   (default /usr/bin/brave-origin)
  -c, --clean      Remove build artifacts

Flags only record what to do. The steps then run once each in one fixed
order, whatever order the flags are given in: clean, refresh, certs,
generate, test, race, build, smoke, then --develop or --run (one of them; they do not return).
A step switches on what it needs: --develop and --smoke build first, and a build,
test or run with no generated templates generates first.

Examples:
  ./build.sh --refresh-vendor --certs
  ./build.sh --generate --build
  ./build.sh --run
  ./build.sh --test -run 'TestX' ./cmd/app/
  ./build.sh --smoke
  ./build.sh --smoke --smoke-browser /usr/bin/chromium
EOF
}

function check_available() {
  local name
  for name in "$@"; do
    if ! command -v "$name" >/dev/null 2>&1; then
      echo "ERROR: required program missing: $name"
      exit 1
    fi
  done
}

function has_generated_templates() {
  compgen -G "$ROOT_DIR/internal/lab/*_templ.go" >/dev/null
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

function run_refresh_chartjs() {
  check_available curl
  echo "==> Downloading Chart.js $CHARTJS_VERSION"
  fetch "$CHARTJS_BASE/dist/chart.umd.min.js" "$CHARTJS_DIR/chart.umd.min.js"
  fetch "$CHARTJS_BASE/LICENSE.md" "$CHARTJS_DIR/LICENSE.md"
  printf '%s\n' "$CHARTJS_VERSION" > "$CHARTJS_DIR/chartjs.version"
}

function run_refresh_normalize() {
  check_available curl
  echo "==> Downloading modern-normalize $NORMALIZE_VERSION"
  fetch "$NORMALIZE_BASE/modern-normalize.css" "$VENDOR_DIR/modern-normalize.css"
  fetch "$NORMALIZE_BASE/license" "$VENDOR_DIR/modern-normalize.LICENSE"
  printf '%s\n' "$NORMALIZE_VERSION" > "$VENDOR_DIR/modern-normalize.version"
}

function run_refresh_todomvc() {
  check_available curl
  echo "==> Downloading todomvc-app-css $TODOMVC_VERSION"
  fetch "$TODOMVC_BASE/index.css" "$TODOMVC_DIR/index.css"
  fetch "$TODOMVC_BASE/license" "$TODOMVC_DIR/LICENSE"
  printf '%s\n' "$TODOMVC_VERSION" > "$TODOMVC_DIR/todomvc.version"
}

function run_certs() {
  echo "==> Making the local TLS certificate"
  mkdir -p "$CERT_DIR"
  (cd "$ROOT_DIR" && mkcert -cert-file certs/lab.pem -key-file certs/lab-key.pem localhost 127.0.0.1 ::1)
}

# check_smoke is the smoke test's preflight: the programs, browser and certificate it needs.
# A certificate that --certs is about to make is not checked.
function check_smoke() {
  check_available playwright-cli mkcert curl jq
  if [[ ! -x "$SMOKE_BROWSER" ]]; then
    echo "ERROR: browser missing: $SMOKE_BROWSER"
    exit 1
  fi
  if [[ "$DO_CERTS" != "true" && ( ! -f "$CERT_DIR/lab.pem" || ! -f "$CERT_DIR/lab-key.pem" ) ]]; then
    echo "ERROR: no TLS certificate in $CERT_DIR; run ./build.sh --certs"
    exit 1
  fi
}

# What run_smoke has started, for stop_smoke.
SMOKE_DIR=""     # scratch directory: browser config, playwright-cli output, server log
SMOKE_PID=""     # the app serving the smoke test
SMOKE_SESSION="" # the playwright-cli browser session

# pw runs playwright-cli in the smoke test's browser session, inside the scratch directory, so
# its output files stay out of the repository.
function pw() {
  (cd "$SMOKE_DIR" && playwright-cli -s="$SMOKE_SESSION" "$@")
}

# stop_smoke stops whatever run_smoke started: the browser, the server and the scratch
# directory. It runs on every exit (trap) and does nothing once all is stopped.
function stop_smoke() {
  if [[ -n "$SMOKE_SESSION" ]]; then
    pw close >/dev/null 2>&1 || true
    SMOKE_SESSION=""
  fi
  if [[ -n "$SMOKE_PID" ]]; then
    kill "$SMOKE_PID" 2>/dev/null || true
    wait "$SMOKE_PID" 2>/dev/null || true
    SMOKE_PID=""
  fi
  if [[ -n "$SMOKE_DIR" ]]; then
    rm -rf "$SMOKE_DIR"
    SMOKE_DIR=""
  fi
}

# smoke_fail reports why the smoke test cannot go on, with the end of the server's log, and
# exits; the trap stops everything.
function smoke_fail() {
  echo "ERROR: smoke test: $1"
  if [[ -n "$SMOKE_DIR" && -s "$SMOKE_DIR/server.log" ]]; then
    echo "--- last lines of the server log"
    tail -n 20 "$SMOKE_DIR/server.log"
  fi
  exit 1
}

# run_smoke serves the built app on SMOKE_LISTEN and opens each comparison page the index
# links to in headless Brave. After SMOKE_WAIT seconds a page fails when its console holds an
# error, from the page or any pane, or when any of its #wire-<col> lists is empty.
function run_smoke() {
  local base="https://$SMOKE_LISTEN"
  local ca bin
  ca="$(mkcert -CAROOT)/rootCA.pem"
  bin="$(resolve_bin_path)"
  echo "==> Smoke test on $base/"
  if (exec 3<>"/dev/tcp/${SMOKE_LISTEN%:*}/${SMOKE_LISTEN##*:}") 2>/dev/null; then
    echo "ERROR: smoke test: something already listens on $SMOKE_LISTEN"
    exit 1
  fi
  trap stop_smoke EXIT
  trap 'exit 130' INT  # 128 + the signal's number, as the shell reports it
  trap 'exit 143' TERM
  SMOKE_DIR="$(mktemp -d)"
  (cd "$ROOT_DIR" && exec "$bin" serve --listen "$SMOKE_LISTEN") >"$SMOKE_DIR/server.log" 2>&1 &
  SMOKE_PID=$!
  local deadline=$((SECONDS + 10))
  until curl -fsS --max-time 2 --cacert "$ca" -o /dev/null "$base/ping" 2>/dev/null; do
    if ! kill -0 "$SMOKE_PID" 2>/dev/null; then
      smoke_fail "the server exited before answering /ping"
    fi
    if ((SECONDS >= deadline)); then
      smoke_fail "no answer from $base/ping after 10 s"
    fi
    sleep 0.2
  done

  local slugs
  slugs="$(curl -fsS --max-time 10 --cacert "$ca" "$base/" | grep -o 'href="/x/[a-z0-9-]*"' | sed -e 's|^href="/x/||' -e 's|"$||')" ||
    smoke_fail "the index links to no comparison page"

  jq -n --arg b "$SMOKE_BROWSER" '{browser: {launchOptions: {executablePath: $b, headless: true}}}' \
    >"$SMOKE_DIR/cli.config.json"
  SMOKE_SESSION="lab-smoke-$$"
  pw open --config="$SMOKE_DIR/cli.config.json" >/dev/null ||
    smoke_fail "playwright-cli could not open $SMOKE_BROWSER"

  # The eval answers with the number of wire lists, then the ids of the empty ones; any other
  # answer, an empty one included, fails the page.
  local wire_check='() => { const lists = [...document.querySelectorAll("ol.wire[id^=wire-]")]; return [lists.length, ...lists.filter((l) => l.children.length === 0).map((l) => l.id)].join(" "); }'
  local slug console wire lists empty pages=0 failed=0
  for slug in $slugs; do
    pages=$((pages + 1))
    pw goto "$base/x/$slug" >/dev/null || smoke_fail "the browser could not open $base/x/$slug"
    sleep "$SMOKE_WAIT"
    console="$(pw --raw console error)" || smoke_fail "could not read the console of /x/$slug"
    wire="$(pw --raw eval "$wire_check")" || smoke_fail "could not read the wire panels of /x/$slug"
    read -r lists empty <<<"$(tr -d '"' <<<"$wire")"
    if [[ "$console" != *"(Errors: 0,"* ]]; then
      echo "FAIL /x/$slug: the console has errors:"
      sed -n 's/^/    /p' <<<"$console"
      failed=$((failed + 1))
    elif [[ ! "$lists" =~ ^[1-9][0-9]*$ ]]; then
      echo "FAIL /x/$slug: no wire panels found; the check answered '$wire'"
      failed=$((failed + 1))
    elif [[ -n "$empty" ]]; then
      echo "FAIL /x/$slug: empty wire panels after ${SMOKE_WAIT} s: $empty"
      failed=$((failed + 1))
    else
      echo "ok   /x/$slug: $lists wire panels filled, no console errors"
    fi
  done
  stop_smoke
  trap - EXIT INT TERM
  if ((failed > 0)); then
    echo "ERROR: smoke test failed on $failed of $pages pages"
    exit 1
  fi
  echo "==> Smoke test passed: $pages pages"
}

# --- Parse: record what was asked for; run nothing. ---
DO_REFRESH_NORMALIZE=false
DO_REFRESH_HTMX=false
DO_REFRESH_DATASTAR=false
DO_REFRESH_CHARTJS=false
DO_REFRESH_TODOMVC=false
DO_CERTS=false
DO_RACE=false
DO_SMOKE=false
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
    -J|--refresh-chartjs)
      DO_REFRESH_CHARTJS=true
      shift
      ;;
    -M|--refresh-todomvc)
      DO_REFRESH_TODOMVC=true
      shift
      ;;
    -V|--refresh-vendor)
      DO_REFRESH_CHARTJS=true
      DO_REFRESH_TODOMVC=true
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
    -s|--smoke)
      DO_SMOKE=true
      shift
      ;;
    --smoke-browser)
      if [[ $# -lt 2 || -z "$2" ]]; then
        echo "ERROR: --smoke-browser needs a path"
        exit 1
      fi
      SMOKE_BROWSER="$2"
      shift 2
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
if [[ "$DO_DEVELOP" == "true" || "$DO_SMOKE" == "true" ]]; then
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
# Preflight: mkcert, and what the smoke test needs, before any slow step; find or install air
# before any slow step, so a host that cannot develop fails first.
if [[ "$DO_CERTS" == "true" ]]; then
  check_available mkcert
fi
if [[ "$DO_SMOKE" == "true" ]]; then
  check_smoke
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

if [[ "$DO_REFRESH_CHARTJS" == "true" ]]; then
  run_refresh_chartjs
fi

if [[ "$DO_REFRESH_TODOMVC" == "true" ]]; then
  run_refresh_todomvc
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

if [[ "$DO_SMOKE" == "true" ]]; then
  run_smoke
fi

# Last: these run the app and do not return.
if [[ "$DO_DEVELOP" == "true" ]]; then
  run_develop
fi

if [[ "$DO_RUN" == "true" ]]; then
  run_app "${RUN_ARGS[@]}"
fi
