#!/usr/bin/env bash

# Shared lifecycle, evidence, Go-test, and result handling for acc019.

export PYTHONDONTWRITEBYTECODE=1
export TZ=UTC

ACC_SCENARIO="${ACC_SCENARIO:-unknown}"
ACC_ACCEPTANCE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
ACC_REPO_ROOT="$(cd "$ACC_ACCEPTANCE_DIR/../../../.." && pwd)"
ACC_LIB_DIR="$ACC_ACCEPTANCE_DIR/scenarios/lib"
ACC_TMP=""
ACC_CODE=""
ACC_ORIGIN=""
ACC_CHECKPOINT=""
ACC_CONTAINER=""
ACC_IMAGE=""
ACC_HOST_GOROOT=""
ACC_HOST_GOMODCACHE=""
ACC_CONTAINER_GOROOT="/opt/acc019/goroot"
ACC_CONTAINER_GOMODCACHE="/opt/acc019/gomodcache"
ACC_TMUX_SESSION=""
ACC_DOCKER_TAG=""
ACC_OWNS_E2E_TMP=false

acc_init() {
    ACC_SCENARIO="$1"
    umask 077
    ACC_TMP="$(mktemp -d "${TMPDIR:-/tmp}/pgcenter-acc019-${ACC_SCENARIO}.XXXXXX")" || exit 2
    chmod 0700 "$ACC_TMP"
    case "$ACC_TMP" in
        "$ACC_REPO_ROOT"/*) printf 'temporary directory must be outside Git\n' >&2; exit 2 ;;
    esac
}

scenario_cleanup() {
    :
}

acc_cleanup() {
    set +e
    scenario_cleanup
    if [ -n "$ACC_TMUX_SESSION" ] && [ -n "$ACC_CONTAINER" ]; then
        timeout 15 docker exec "$ACC_CONTAINER" tmux kill-session -t "$ACC_TMUX_SESSION" >/dev/null 2>&1
        ACC_TMUX_SESSION=""
    fi
    if [ -n "$ACC_CONTAINER" ]; then
        timeout 20 docker rm -f "$ACC_CONTAINER" >/dev/null 2>&1
        ACC_CONTAINER=""
    fi
    if [ -n "$ACC_DOCKER_TAG" ]; then
        timeout 30 docker image rm -f "$ACC_DOCKER_TAG" >/dev/null 2>&1
        ACC_DOCKER_TAG=""
    fi
    if [ "$ACC_OWNS_E2E_TMP" = true ]; then
        rm -rf -- /tmp/pgcenter-e2e
        ACC_OWNS_E2E_TMP=false
    fi
    if [ -n "$ACC_TMP" ]; then
        rm -rf -- "$ACC_TMP"
        ACC_TMP=""
    fi
}

acc_on_exit() {
    local status="$1"
    trap - EXIT
    acc_cleanup
    if [ -z "$ACC_CODE" ]; then
        ACC_CODE=2
        ACC_ORIGIN=harness
        if [ "$status" -eq 0 ]; then
            ACC_CHECKPOINT=missing_scenario_result
        else
            ACC_CHECKPOINT=unexpected_exit
        fi
    fi
    printf 'ACC_RESULT origin=%s checkpoint=%s\n' "$ACC_ORIGIN" "$ACC_CHECKPOINT"
    exit "$ACC_CODE"
}

acc_finish() {
    ACC_CODE="$1"
    ACC_ORIGIN="$2"
    ACC_CHECKPOINT="$3"
    exit "$ACC_CODE"
}

acc_require_tools() {
    local tool
    for tool in "$@"; do
        if ! command -v "$tool" >/dev/null 2>&1; then
            acc_finish 2 environment "missing_${tool}"
        fi
    done
}

acc_run() {
    local output="$1"
    local seconds="$2"
    shift 2
    set +e
    timeout "$seconds" "$@" >"$output" 2>&1
    ACC_RUN_STATUS=$?
    set -e
    return 0
}

acc_build_current() {
    local output="$1"
    if ! (cd "$ACC_REPO_ROOT" && timeout 300 env CGO_ENABLED=0 go build -buildvcs=false -o "$output" ./cmd) >"$ACC_TMP/build-current.log" 2>&1; then
        acc_emit_sanitized_log build-current "$ACC_TMP/build-current.log"
        acc_finish 2 environment current_binary_build_failed
    fi
    acc_assert_sanitized "$ACC_TMP/build-current.log"
}

acc_default_image() {
    if [ -n "${ACCEPTANCE_TEST_IMAGE:-}" ]; then
        printf '%s\n' "$ACCEPTANCE_TEST_IMAGE"
        return
    fi
    awk '/^[[:space:]]+container:[[:space:]]*/ {sub(/^[[:space:]]*container:[[:space:]]*/, ""); print; exit}' \
        "$ACC_REPO_ROOT/.github/workflows/default.yml"
}

acc_start_environment() {
    ACC_IMAGE="$(acc_default_image)"
    if [ -z "$ACC_IMAGE" ]; then
        acc_finish 2 harness default_test_image_unavailable
    fi
    if ! ACC_HOST_GOROOT="$(go env GOROOT)" || ! ACC_HOST_GOMODCACHE="$(go env GOMODCACHE)"; then
        acc_finish 2 environment host_go_environment_unavailable
    fi
    if [ ! -x "$ACC_HOST_GOROOT/bin/go" ] || [ ! -d "$ACC_HOST_GOMODCACHE" ]; then
        acc_finish 2 environment host_go_environment_unavailable
    fi
    local name="acc019-${ACC_SCENARIO,,}-$$-${RANDOM}"
    local publish=()
    local port
    for port in 21914 21915 21916 21917 21918 21919 22919; do
        publish+=(--publish "127.0.0.1:${port}:${port}")
    done
    if ! docker run --detach --name "$name" "${publish[@]}" \
        --mount "type=bind,source=$ACC_REPO_ROOT,target=$ACC_REPO_ROOT,readonly" \
        --mount "type=bind,source=$ACC_HOST_GOROOT,target=$ACC_CONTAINER_GOROOT,readonly" \
        --mount "type=bind,source=$ACC_HOST_GOMODCACHE,target=$ACC_CONTAINER_GOMODCACHE,readonly" \
        --mount "type=bind,source=$ACC_TMP,target=/acc019" \
        --entrypoint /bin/bash "$ACC_IMAGE" -c 'sleep infinity' \
        >"$ACC_TMP/container-id" 2>"$ACC_TMP/docker-run.log"; then
        acc_emit_sanitized_log docker-run "$ACC_TMP/docker-run.log"
        acc_finish 2 environment disposable_test_container_start_failed
    fi
    ACC_CONTAINER="$name"
    if ! timeout 300 docker exec "$ACC_CONTAINER" /usr/local/bin/prepare-test-environment.sh \
        >"$ACC_TMP/prepare.log" 2>&1; then
        acc_emit_sanitized_log prepare "$ACC_TMP/prepare.log"
        acc_finish 2 environment prepare_test_environment_failed
    fi
    acc_assert_sanitized "$ACC_TMP/prepare.log"
    for port in 21914 21915 21916 21917 21918 21919; do
        local ready=false
        local attempt
        for attempt in $(seq 1 45); do
            if timeout 3 pg_isready -h 127.0.0.1 -p "$port" -U postgres -d pgcenter_fixtures -t 2 -q; then
                ready=true
                break
            fi
            sleep 1
        done
        if [ "$ready" != true ]; then
            acc_finish 2 environment "postgres_${port}_not_ready"
        fi
    done
}

acc_psql() {
    local port="$1"
    shift
    timeout 20 psql -h 127.0.0.1 -p "$port" -U postgres -d pgcenter_fixtures \
        -X -v ON_ERROR_STOP=1 -qAt "$@"
}

acc_standby_psql() {
    timeout 20 docker exec "$ACC_CONTAINER" psql -h 127.0.0.1 -p 22919 -U postgres -d pgcenter_fixtures \
        -X -v ON_ERROR_STOP=1 -qAt "$@"
}

acc_go_test() {
    local output="$1"
    local seconds="$2"
    shift 2
    local fixture=()
    if [ -n "${ACC019_RECOVERY_FIXTURE:-}" ]; then
        fixture=(--env "ACC019_RECOVERY_FIXTURE=$ACC019_RECOVERY_FIXTURE")
    fi
    acc_run "$output" "$seconds" docker exec \
        --user "$(id -u):$(id -g)" \
        --workdir "$ACC_REPO_ROOT" \
        --env "HOME=/tmp/acc019-go/home" \
        --env "GOROOT=$ACC_CONTAINER_GOROOT" \
        --env "PATH=$ACC_CONTAINER_GOROOT/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin" \
        --env "GOPATH=/tmp/acc019-go/gopath" \
        --env "GOMODCACHE=$ACC_CONTAINER_GOMODCACHE" \
        --env "GOCACHE=/tmp/acc019-go/gocache" \
        --env "CGO_ENABLED=1" \
        --env "GOTOOLCHAIN=local" \
        --env "GOPROXY=off" \
        --env "GOFLAGS=-mod=readonly" \
        "${fixture[@]}" "$ACC_CONTAINER" go test "$@"
}

acc_external_file() {
    local variable="$1"
    local value="${!variable:-}"
    if [ -z "$value" ] || [ ! -f "$value" ]; then
        acc_finish 2 environment "missing_${variable}"
    fi
    case "$value" in
        "$ACC_REPO_ROOT"/*) acc_finish 2 harness external_raw_evidence_inside_git ;;
    esac
    ACC_EXTERNAL_FILE="$value"
}

acc_hash() {
    local label="$1"
    local file="$2"
    local digest
    digest="$(sha256sum "$file" | awk '{print $1}')"
    printf 'ACC_OBSERVATION name=%s sha256=%s\n' "$label" "$digest"
}

sanitize_file() {
    local input="$1"
    local output="$2"
    local replacements=(--replace "$ACC_TMP=<TMP>")
    if [ -n "$ACC_CONTAINER" ]; then
        replacements+=(--replace "$ACC_CONTAINER=<CONTAINER>")
    fi
    if [ -n "$ACC_TMUX_SESSION" ]; then
        replacements+=(--replace "$ACC_TMUX_SESSION=<TMUX>")
    fi
    python3 "$ACC_LIB_DIR/sanitize.py" sanitize \
        --input "$input" --output "$output" "${replacements[@]}"
}

assert_sanitized() {
    python3 "$ACC_LIB_DIR/sanitize.py" check --input "$1"
}

acc_assert_sanitized() {
    if ! assert_sanitized "$1"; then
        acc_finish 2 harness sanitization_check_failed
    fi
}

acc_sanitize_evidence() {
    local name="$1"
    local input="$2"
    local output="$ACC_TMP/$name.sanitized"
    if ! sanitize_file "$input" "$output"; then
        return 1
    fi
    if ! assert_sanitized "$output"; then
        return 1
    fi
    printf '%s\n' "$output"
}

acc_emit_sanitized_log() {
    local name="$1"
    local input="$2"
    local output="$ACC_TMP/$name.diagnostic.sanitized"
    local line
    if ! sanitize_file "$input" "$output"; then
        printf 'ACC_DIAGNOSTIC name=%s text=redaction_failed\n' "$name"
        return
    fi
    while IFS= read -r line || [ -n "$line" ]; do
        printf 'ACC_DIAGNOSTIC name=%s text=%s\n' "$name" "$line"
    done <"$output"
}

acc_check() {
    local checkpoint="$1"
    shift
    set +e
    "$@"
    local status=$?
    set -e
    case "$status" in
        0) return 0 ;;
        1) acc_finish 1 expectation "$checkpoint" ;;
        *) acc_finish 2 fixture assertion_tool_failed ;;
    esac
}

acc_named_tests() {
    local checkpoint="$1"
    local log="$2"
    local status="$3"
    shift 3
    local args=()
    local name
    for name in "$@"; do
        args+=(--test "$name")
    done
    if [ "$status" -eq 124 ]; then
        acc_finish 2 environment go_test_timeout
    fi
    if ! python3 "$ACC_LIB_DIR/gotest.py" require --log "$log" --status "$status" "${args[@]}"; then
        acc_emit_sanitized_log go-test "$log"
        acc_finish 1 expectation "$checkpoint"
    fi
}

acc_named_ci_tests() {
    local checkpoint="$1"
    local log="$2"
    shift 2
    local args=()
    local name
    for name in "$@"; do
        args+=(--test "$name")
    done
    if ! python3 "$ACC_LIB_DIR/gotest.py" require --log "$log" --status 0 --allow-other-skips "${args[@]}"; then
        acc_emit_sanitized_log go-test-ci "$log"
        acc_finish 1 expectation "$checkpoint"
    fi
}

acc_probe_tests() {
    local log="$1"
    local status="$2"
    shift 2
    local args=()
    local name
    for name in "$@"; do
        args+=(--test "$name")
    done
    if [ "$status" -eq 124 ]; then
        acc_finish 2 environment go_test_probe_timeout
    fi
    python3 "$ACC_LIB_DIR/gotest.py" probe --log "$log" --status "$status" "${args[@]}"
}
