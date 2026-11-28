#!/usr/bin/env bash
# kind: new
# covers: AC-5, AC-31, AC-32, AC-33, AC-34
# base_checkpoint: standby_fixture_and_named_tests_missing
# Prove six primary endpoints before classifying; feature mode requires local and external four-test PASS evidence.

set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/lib/common.sh"
acc_init SC-7
trap 'acc_on_exit $?' EXIT

acc_require_tools docker go psql pg_isready python3 timeout sha256sum awk seq sleep
acc_start_environment
cd "$ACC_REPO_ROOT"

for version in 14 15 16 17 18 19; do
    port="219${version}"
    identity="$(acc_psql "$port" -c "SELECT current_setting('server_version_num')::int / 10000, pg_is_in_recovery()")"
    if [ "$identity" != "${version}|f" ]; then
        acc_finish 2 fixture "primary_identity_${port}_mismatch"
    fi
done

targeted="$ACC_TMP/standby-targeted.raw"
acc_run "$targeted" 360 go test -race -v ./internal/query \
    -run '^(TestStandbyFixtureReady|TestPgStatRecoveryStandby|TestReplicationSlotsStandby|TestOverviewReplicationStandby)$' -count=1
targeted_status=$ACC_RUN_STATUS
targeted_sanitized="$(acc_sanitize_evidence standby-targeted "$targeted")"
tests=(TestStandbyFixtureReady TestPgStatRecoveryStandby TestReplicationSlotsStandby TestOverviewReplicationStandby)
if ! acc_probe_tests "$targeted_sanitized" "$targeted_status" "${tests[@]}" >"$ACC_TMP/targeted.counts"; then
    acc_finish 2 environment standby_targeted_probe_failed
fi
run_total=0
for name in "${tests[@]}"; do
    count="$(awk -F= -v name="$name" '$1 == name {print $2}' "$ACC_TMP/targeted.counts")"
    run_total=$((run_total + count))
done
if [ "$run_total" = 0 ]; then
    acc_finish 1 feature_missing standby_fixture_and_named_tests_missing
fi
if [ "$run_total" != 4 ]; then
    acc_finish 1 expectation partial_standby_acceptance_tests
fi
acc_named_tests standby_local_contract_violation "$targeted_sanitized" "$targeted_status" "${tests[@]}"

digest="${ACC019_TEST_IMAGE_DIGEST:-}"
if [ -z "$digest" ]; then
    acc_finish 2 environment missing_ACC019_TEST_IMAGE_DIGEST
fi
acc_check workflow_image_pin_mismatch \
    python3 "$ACC_LIB_DIR/infrastructure.py" pins --repo "$ACC_REPO_ROOT" --digest "$digest"

acc_external_file ACC019_REGISTRY_EVIDENCE
registry_sanitized="$(acc_sanitize_evidence registry-evidence "$ACC_EXTERNAL_FILE")"
if ! python3 "$ACC_LIB_DIR/infrastructure.py" registry --evidence "$registry_sanitized" --digest "$digest"; then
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
if ! python3 "$ACC_LIB_DIR/infrastructure.py" run-url --url "$ci_url"; then
    acc_finish 2 environment standby_ci_run_url_rejected
fi
acc_external_file ACC019_CI_LOG
ci_sanitized="$(acc_sanitize_evidence standby-ci "$ACC_EXTERNAL_FILE")"
acc_named_ci_tests standby_ci_named_evidence_violation "$ci_sanitized" "${tests[@]}"

if ! acc_psql 22919 -c "SELECT pg_is_in_recovery(), pause_state, pg_last_wal_receive_lsn() IS NOT NULL, (SELECT count(*) FROM pg_replication_slots WHERE slot_name LIKE 'pgcenter_019_standby_physical_%') FROM pg_stat_recovery" \
    >"$ACC_TMP/standby-final.txt" 2>"$ACC_TMP/standby-final.err"; then
    acc_finish 2 environment standby_readiness_or_cleanup_unavailable
fi
if [ "$(tr -d '\r' <"$ACC_TMP/standby-final.txt")" != 't|not paused|t|0' ]; then
    acc_finish 1 expectation standby_readiness_or_cleanup_mismatch
fi
acc_assert_sanitized "$ACC_TMP/standby-final.txt"
acc_assert_sanitized "$ACC_TMP/standby-final.err"
acc_hash standby_local_targeted "$targeted_sanitized"
acc_hash standby_ci_targeted "$ci_sanitized"
acc_hash standby_registry_evidence "$registry_sanitized"
acc_hash standby_final_cleanup "$ACC_TMP/standby-final.txt"
acc_finish 0 pass complete
