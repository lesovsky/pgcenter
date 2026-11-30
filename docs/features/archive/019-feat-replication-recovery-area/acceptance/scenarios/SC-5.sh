#!/usr/bin/env bash
# kind: new
# covers: AC-23, AC-24
# base_checkpoint: new_live_only_exclusions_missing
# Record real PG14/PG19 archives and inspect sanitized INFO, report flags, and tar members.

set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/lib/common.sh"
acc_init SC-5
trap 'acc_on_exit $?' EXIT

acc_require_tools docker go psql pg_isready python3 timeout sha256sum awk seq sleep
acc_start_environment
acc_build_current "$ACC_TMP/pgcenter"
cd "$ACC_REPO_ROOT"

help="$ACC_TMP/report-help.raw"
acc_run "$help" 30 "$ACC_TMP/pgcenter" report --help
if [ "$ACC_RUN_STATUS" -ne 0 ]; then
    acc_finish 2 environment report_help_failed
fi
help_sanitized="$(acc_sanitize_evidence report-help "$help")"

mode=auto
for version in 14 19; do
    port="219${version}"
    archive="$ACC_TMP/record-${version}.tar"
    output="$ACC_TMP/record-${version}.raw"
    acc_run "$output" 120 "$ACC_TMP/pgcenter" record -i 1s -c 2 \
        -h 127.0.0.1 -p "$port" -U postgres -d pgcenter_fixtures -f "$archive"
    status=$ACC_RUN_STATUS
    sanitized="$(acc_sanitize_evidence "record-${version}" "$output")"
    if [ "$status" -ne 0 ]; then
        acc_emit_sanitized_log "record-${version}" "$sanitized"
        acc_finish 2 environment "record_pg${version}_failed"
    fi
    acc_check "record_contract_pg${version}_violation" \
        python3 "$ACC_LIB_DIR/recordings.py" validate --mode auto --version "$version" \
        --log "$sanitized" --archive "$archive" --report-help "$help_sanitized"
    acc_hash "record_pg${version}" "$sanitized"
done

recovery_info='INFO: recovery is not recordable (live TUI only), skip recording it'
subscription_info='INFO: subscription is not recordable (live TUI only), skip recording it'
recovery_count=0
subscription_count=0
for version in 14 19; do
    sanitized="$ACC_TMP/record-${version}.sanitized"
    if grep -Fqx "$recovery_info" "$sanitized"; then recovery_count=$((recovery_count + 1)); fi
    if grep -Fqx "$subscription_info" "$sanitized"; then subscription_count=$((subscription_count + 1)); fi
done
if [ "$recovery_count" = 0 ] && [ "$subscription_count" = 0 ]; then
    acc_finish 1 feature_missing new_live_only_exclusions_missing
fi
if [ "$recovery_count" != 2 ] || [ "$subscription_count" != 2 ]; then
    acc_finish 1 expectation partial_live_only_exclusions
fi
for version in 14 19; do
    acc_check "record_contract_pg${version}_violation" \
        python3 "$ACC_LIB_DIR/recordings.py" validate --mode feature --version "$version" \
        --log "$ACC_TMP/record-${version}.sanitized" --archive "$ACC_TMP/record-${version}.tar" \
        --report-help "$help_sanitized"
done
acc_finish 0 pass complete
