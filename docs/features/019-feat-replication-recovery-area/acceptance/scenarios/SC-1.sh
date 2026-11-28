#!/usr/bin/env bash
# kind: new
# covers: AC-1, AC-2, AC-3, AC-4, AC-5
# base_checkpoint: pg19_replslots_extensions_missing
# Prove legacy PG14-19 replslots first, then require exact primary and real-standby acceptance tests.

set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/lib/common.sh"
acc_init SC-1
trap 'acc_on_exit $?' EXIT

acc_require_tools docker go psql pg_isready python3 timeout sha256sum awk seq sleep
acc_start_environment
cd "$ACC_REPO_ROOT"

control="$ACC_TMP/replslots-control.raw"
acc_run "$control" 240 go test -race -v ./internal/query \
    -run '^Test_StatReplicationSlotsQueries$' -count=1
control_status=$ACC_RUN_STATUS
control_sanitized="$(acc_sanitize_evidence replslots-control "$control")"
acc_named_tests existing_replslots_positive_control_failed "$control_sanitized" "$control_status" \
    Test_StatReplicationSlotsQueries
acc_hash existing_replslots_control "$control_sanitized"

probe="$ACC_TMP/replslots-feature.raw"
acc_run "$probe" 300 go test -race -v ./internal/query \
    -run '^(TestAcceptanceReplicationSlots|TestReplicationSlotsStandby)$' -count=1
probe_status=$ACC_RUN_STATUS
probe_sanitized="$(acc_sanitize_evidence replslots-feature "$probe")"
if ! acc_probe_tests "$probe_sanitized" "$probe_status" \
    TestAcceptanceReplicationSlots TestReplicationSlotsStandby >"$ACC_TMP/probe.counts"; then
    acc_emit_sanitized_log replslots-feature-probe "$probe_sanitized"
    acc_finish 2 environment replslots_feature_probe_failed
fi
primary_runs="$(awk -F= '$1 == "TestAcceptanceReplicationSlots" {print $2}' "$ACC_TMP/probe.counts")"
standby_runs="$(awk -F= '$1 == "TestReplicationSlotsStandby" {print $2}' "$ACC_TMP/probe.counts")"
if [ "$primary_runs" = 0 ] && [ "$standby_runs" = 0 ]; then
    acc_finish 1 feature_missing pg19_replslots_extensions_missing
fi
if [ "$primary_runs" != 1 ] || [ "$standby_runs" != 1 ]; then
    acc_finish 1 expectation partial_replslots_acceptance_tests
fi
acc_named_tests replslots_acceptance_contract_violation "$probe_sanitized" "$probe_status" \
    TestAcceptanceReplicationSlots TestReplicationSlotsStandby
acc_hash replslots_acceptance "$probe_sanitized"
acc_finish 0 pass complete
