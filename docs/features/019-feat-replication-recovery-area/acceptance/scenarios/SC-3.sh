#!/usr/bin/env bash
# kind: new
# covers: AC-13, AC-14, AC-15, AC-17
# base_checkpoint: recovery_screen_and_standby_unavailable
# Prove PG19 primary recovery visibility before classifying missing recovery and standby behavior.

set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/lib/common.sh"
acc_init SC-3
trap 'acc_on_exit $?' EXIT

acc_require_tools docker go psql pg_isready python3 timeout sha256sum awk seq sleep
acc_start_environment
cd "$ACC_REPO_ROOT"

if ! acc_psql 21919 -c "SELECT current_setting('server_version_num')::int / 10000, pg_is_in_recovery(), (SELECT count(*) FROM pg_stat_recovery)" \
    >"$ACC_TMP/primary-recovery.txt" 2>"$ACC_TMP/primary-recovery.err"; then
    acc_finish 2 environment pg19_primary_recovery_probe_failed
fi
if [ "$(tr -d '\r' <"$ACC_TMP/primary-recovery.txt")" != '19|f|0' ]; then
    acc_finish 2 fixture pg19_primary_recovery_precondition_mismatch
fi
acc_assert_sanitized "$ACC_TMP/primary-recovery.txt"
acc_assert_sanitized "$ACC_TMP/primary-recovery.err"

probe="$ACC_TMP/recovery-tests.raw"
acc_run "$probe" 300 go test -race -v ./internal/query \
    -run '^(TestAcceptanceRecoveryQuery|TestPgStatRecoveryStandby)$' -count=1
probe_status=$ACC_RUN_STATUS
probe_sanitized="$(acc_sanitize_evidence recovery-tests "$probe")"
if ! acc_probe_tests "$probe_sanitized" "$probe_status" \
    TestAcceptanceRecoveryQuery TestPgStatRecoveryStandby >"$ACC_TMP/probe.counts"; then
    acc_emit_sanitized_log recovery-test-probe "$probe_sanitized"
    acc_finish 2 environment recovery_feature_probe_failed
fi
query_runs="$(awk -F= '$1 == "TestAcceptanceRecoveryQuery" {print $2}' "$ACC_TMP/probe.counts")"
standby_runs="$(awk -F= '$1 == "TestPgStatRecoveryStandby" {print $2}' "$ACC_TMP/probe.counts")"
if [ "$query_runs" = 0 ] && [ "$standby_runs" = 0 ]; then
    acc_finish 1 feature_missing recovery_screen_and_standby_unavailable
fi
if [ "$query_runs" != 1 ] || [ "$standby_runs" != 1 ]; then
    acc_finish 1 expectation partial_recovery_acceptance_tests
fi
acc_named_tests recovery_acceptance_contract_violation "$probe_sanitized" "$probe_status" \
    TestAcceptanceRecoveryQuery TestPgStatRecoveryStandby

if ! acc_psql 22919 -c "SELECT pg_is_in_recovery(), pause_state FROM pg_stat_recovery" \
    >"$ACC_TMP/standby-final.txt" 2>"$ACC_TMP/standby-final.err"; then
    acc_finish 2 environment standby_final_state_unavailable
fi
if [ "$(tr -d '\r' <"$ACC_TMP/standby-final.txt")" != 't|not paused' ]; then
    acc_finish 1 expectation standby_not_resumed_after_test
fi
acc_assert_sanitized "$ACC_TMP/standby-final.txt"
acc_assert_sanitized "$ACC_TMP/standby-final.err"
acc_hash recovery_acceptance "$probe_sanitized"
acc_hash standby_final_state "$ACC_TMP/standby-final.txt"
acc_finish 0 pass complete
