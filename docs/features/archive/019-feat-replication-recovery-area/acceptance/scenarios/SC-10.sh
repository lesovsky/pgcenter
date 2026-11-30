#!/usr/bin/env bash
# kind: new
# covers: AC-14
# base_checkpoint: recovery_fixture_renderer_unavailable
# Validate every recovery NULL/boolean fixture and invoke the real renderer test only when present.

set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/lib/common.sh"
acc_init SC-10
trap 'acc_on_exit $?' EXIT

acc_require_tools docker go psql pg_isready python3 timeout sha256sum awk seq sleep
acc_start_environment
fixture="$ACC_ACCEPTANCE_DIR/scenarios/fixtures/recovery-render.json"
python3 "$ACC_LIB_DIR/recovery_render.py" validate --fixture "$fixture"
cd "$ACC_REPO_ROOT"

control="$ACC_TMP/render-control.raw"
acc_go_test "$control" 180 -race -v ./top -run '^Test_printStatData_emptyResult$' -count=1
control_status=$ACC_RUN_STATUS
control_sanitized="$(acc_sanitize_evidence render-control "$control")"
acc_named_tests existing_renderer_positive_control_failed "$control_sanitized" "$control_status" \
    Test_printStatData_emptyResult

probe="$ACC_TMP/recovery-render.raw"
ACC019_RECOVERY_FIXTURE="$fixture" acc_go_test "$probe" 180 \
    -race -v ./top -run '^TestAcceptanceRecoveryRender$' -count=1
probe_status=$ACC_RUN_STATUS
probe_sanitized="$(acc_sanitize_evidence recovery-render "$probe")"
if ! acc_probe_tests "$probe_sanitized" "$probe_status" TestAcceptanceRecoveryRender \
    >"$ACC_TMP/probe.counts"; then
    acc_emit_sanitized_log recovery-render-probe "$probe_sanitized"
    acc_finish 2 environment recovery_render_probe_failed
fi
runs="$(awk -F= '$1 == "TestAcceptanceRecoveryRender" {print $2}' "$ACC_TMP/probe.counts")"
if [ "$runs" = 0 ]; then
    acc_finish 1 feature_missing recovery_fixture_renderer_unavailable
fi
if [ "$runs" != 1 ]; then
    acc_finish 1 expectation duplicate_recovery_renderer_test
fi
acc_named_tests recovery_render_contract_violation "$probe_sanitized" "$probe_status" \
    TestAcceptanceRecoveryRender
acc_hash recovery_renderer "$probe_sanitized"
acc_finish 0 pass complete
