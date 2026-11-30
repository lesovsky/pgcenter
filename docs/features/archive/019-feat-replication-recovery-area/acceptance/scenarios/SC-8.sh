#!/usr/bin/env bash
# kind: regression
# covers: AC-35, AC-36
# Base executes the complete 0.0.11 regression; feature mode binds published digest/full-CI evidence and smokes production Docker locally.

set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/lib/common.sh"
acc_init SC-8
trap 'acc_on_exit $?' EXIT

acc_require_tools git go docker psql pg_isready python3 timeout sha256sum awk seq sleep make tar cp mkdir

if ! python3 "$ACC_LIB_DIR/infrastructure.py" classify --repo "$ACC_REPO_ROOT" >"$ACC_TMP/mode.txt"; then
    acc_finish 1 expectation inconsistent_workflow_image_pins
fi
mode=""
pinned_digest=""
read -r mode pinned_digest <"$ACC_TMP/mode.txt"

source_dir="$ACC_TMP/source"
if ! git clone --quiet --no-hardlinks "$ACC_REPO_ROOT" "$source_dir" || \
    ! git -C "$source_dir" checkout --quiet --detach "$(git -C "$ACC_REPO_ROOT" rev-parse HEAD)"; then
    acc_finish 2 environment source_checkout_failed
fi

run_source_gate() {
    local name="$1"
    local seconds="$2"
    shift 2
    local log="$ACC_TMP/$name.raw"
    set +e
    (cd "$source_dir" && timeout "$seconds" "$@") >"$log" 2>&1
    local status=$?
    set -e
    local sanitized
    sanitized="$(acc_sanitize_evidence "$name" "$log")"
    if [ "$status" -ne 0 ]; then
        acc_emit_sanitized_log "$name" "$sanitized"
        acc_finish 2 environment "${name}_failed"
    fi
    acc_hash "$name" "$sanitized"
}

build_production_docker() {
    ACC_DOCKER_TAG="pgcenter:acc019-sc8-$$-${RANDOM}"
    local log="$ACC_TMP/production-docker-build.raw"
    set +e
    timeout 600 docker build --tag "$ACC_DOCKER_TAG" "$source_dir" >"$log" 2>&1
    local status=$?
    set -e
    local sanitized
    sanitized="$(acc_sanitize_evidence production-docker-build "$log")"
    if [ "$status" -ne 0 ]; then
        acc_emit_sanitized_log production-docker-build "$sanitized"
        acc_finish 2 environment production_docker_build_failed
    fi
    acc_run "$ACC_TMP/production-docker-smoke.raw" 60 docker run --rm "$ACC_DOCKER_TAG" pgcenter --version
    local smoke_status=$ACC_RUN_STATUS
    local smoke_sanitized
    smoke_sanitized="$(acc_sanitize_evidence production-docker-smoke "$ACC_TMP/production-docker-smoke.raw")"
    if [ "$smoke_status" -ne 0 ]; then
        acc_emit_sanitized_log production-docker-smoke "$smoke_sanitized"
        acc_finish 2 environment production_docker_version_smoke_failed
    fi
    acc_hash production_docker_build "$sanitized"
    acc_hash production_docker_version "$smoke_sanitized"
}

if [ "$mode" = base ]; then
    acc_start_environment
    export GOBIN="$ACC_TMP/gobin"
    mkdir -p "$GOBIN"
    export PATH="$GOBIN:$PATH"
    go version
    run_source_gate install-golangci-lint 300 go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
    run_source_gate install-gosec 300 go install github.com/securego/gosec/v2/cmd/gosec@latest
    run_source_gate install-govulncheck 300 go install golang.org/x/vuln/cmd/govulncheck@latest
    run_source_gate make-test 660 make test
    run_source_gate make-lint 420 make lint
    run_source_gate make-vuln 360 make vuln
    run_source_gate make-build 300 make build
    mkdir -p "$ACC_TMP/e2e-bin"
    cp "$source_dir/bin/pgcenter" "$ACC_TMP/e2e-bin/pgcenter"
    if [ -e /tmp/pgcenter-e2e ]; then
        acc_finish 2 environment e2e_temporary_path_already_in_use
    fi
    ACC_OWNS_E2E_TMP=true
    run_source_gate testing-e2e 420 env PATH="$ACC_TMP/e2e-bin:$PATH" ./testing/e2e.sh
    rm -rf -- /tmp/pgcenter-e2e
    ACC_OWNS_E2E_TMP=false
    build_production_docker
    acc_finish 0 pass complete
fi

approved_digest="${ACC019_TEST_IMAGE_DIGEST:-}"
if [ -z "$approved_digest" ]; then
    acc_finish 2 environment missing_ACC019_TEST_IMAGE_DIGEST
fi
if [ "$approved_digest" != "$pinned_digest" ]; then
    acc_finish 1 expectation approved_digest_differs_from_workflow_pin
fi
acc_check feature_workflow_pin_mismatch \
    python3 "$ACC_LIB_DIR/infrastructure.py" pins --repo "$ACC_REPO_ROOT" --digest "$approved_digest"
acc_check release_dependency_mismatch \
    python3 "$ACC_LIB_DIR/infrastructure.py" release --repo "$ACC_REPO_ROOT"

acc_external_file ACC019_REGISTRY_EVIDENCE
registry_sanitized="$(acc_sanitize_evidence registry-evidence "$ACC_EXTERNAL_FILE")"
if ! python3 "$ACC_LIB_DIR/infrastructure.py" registry --evidence "$registry_sanitized" --digest "$approved_digest"; then
    acc_finish 2 environment registry_publication_evidence_rejected
fi
acc_external_file ACC019_APT_EVIDENCE
apt_sanitized="$(acc_sanitize_evidence apt-evidence "$ACC_EXTERNAL_FILE")"
if ! python3 "$ACC_LIB_DIR/infrastructure.py" apt --evidence "$apt_sanitized"; then
    acc_finish 2 environment stable_pg19_apt_evidence_rejected
fi
ci_url="${ACC019_CI_RUN_URL:-}"
if [ -z "$ci_url" ]; then
    acc_finish 2 environment missing_ACC019_CI_RUN_URL
fi
acc_external_file ACC019_CI_SUMMARY
summary_sanitized="$(acc_sanitize_evidence full-ci-summary "$ACC_EXTERNAL_FILE")"
acc_external_file ACC019_CI_LOG
ci_sanitized="$(acc_sanitize_evidence full-ci "$ACC_EXTERNAL_FILE")"
if ! python3 "$ACC_LIB_DIR/infrastructure.py" full-ci --log "$ci_sanitized" --summary "$summary_sanitized" \
    --url "$ci_url" --digest "$approved_digest"; then
    acc_finish 2 environment full_ci_evidence_rejected
fi
acc_named_ci_tests full_ci_standby_named_evidence_violation "$ci_sanitized" \
    TestStandbyFixtureReady TestPgStatRecoveryStandby TestReplicationSlotsStandby TestOverviewReplicationStandby
build_production_docker
acc_hash feature_registry_evidence "$registry_sanitized"
acc_hash feature_apt_evidence "$apt_sanitized"
acc_hash feature_full_ci_summary "$summary_sanitized"
acc_hash feature_full_ci_log "$ci_sanitized"
acc_finish 0 pass complete
