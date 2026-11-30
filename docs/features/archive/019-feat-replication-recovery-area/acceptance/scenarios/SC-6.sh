#!/usr/bin/env bash
# kind: new
# covers: AC-25, AC-26, AC-27, AC-28, AC-29, AC-30
# base_checkpoint: pg19_new_layout_and_requested_new_sort_missing
# Replay safe legacy archives on base; feature mode adds new/mixed/sort/dimension/version controls.

set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/lib/common.sh"
acc_init SC-6
trap 'acc_on_exit $?' EXIT

acc_require_tools go python3 timeout sha256sum awk
acc_build_current "$ACC_TMP/pgcenter"
cd "$ACC_REPO_ROOT"

describe="$ACC_TMP/describe.raw"
acc_run "$describe" 30 "$ACC_TMP/pgcenter" report -d -L
describe_status=$ACC_RUN_STATUS
describe_sanitized="$(acc_sanitize_evidence describe "$describe")"
if [ "$describe_status" -ne 0 ]; then
    acc_finish 2 environment replslots_describe_failed
fi
new_descriptions=0
for name in mem_exceeded slotsync_skips skip_age skip_reason; do
    if grep -q "^- ${name}" "$describe_sanitized"; then
        new_descriptions=$((new_descriptions + 1))
    fi
done
if [ "$new_descriptions" -ne 0 ] && [ "$new_descriptions" -ne 4 ]; then
    acc_finish 1 expectation partial_replslots_descriptions
fi

make_archive() {
    local name="$1"
    shift
    python3 "$ACC_LIB_DIR/replslots_fixtures.py" generate --archive "$ACC_TMP/$name.tar" "$@"
    python3 "$ACC_LIB_DIR/replslots_fixtures.py" validate --archive "$ACC_TMP/$name.tar" "$@"
}

make_archive old-14 --kind old --version 140000
make_archive old-19 --kind old --version 190000
make_archive new-19 --kind new
for direction in old-to-new new-to-old; do
    make_archive "mixed-$direction" --kind mixed --direction "$direction"
done
for control in near-miss-name near-miss-order ncols-inflated ncols-understated pg14-new pg18-new; do
    make_archive "invalid-$control" --kind invalid --invalid "$control"
done

run_report() {
    local name="$1"
    shift
    mapfile -t bounds < <(python3 "$ACC_LIB_DIR/replslots_fixtures.py" bounds --archive "$ACC_TMP/$name.tar")
    acc_run "$ACC_TMP/$name.raw" 45 "$ACC_TMP/pgcenter" report -L -f "$ACC_TMP/$name.tar" \
        -s "${bounds[0]}" -e "${bounds[1]}" -t 32 "$@"
}

for name in old-14 old-19; do
    run_report "$name"
    sanitized="$(acc_sanitize_evidence "$name" "$ACC_TMP/$name.raw")"
    acc_check "legacy_${name}_replay_failed" \
        python3 "$ACC_LIB_DIR/replslots_reports.py" same --output "$sanitized" \
        --status "$ACC_RUN_STATUS" --layout old
    acc_hash "$name" "$sanitized"
done

if [ "$new_descriptions" = 0 ]; then
    acc_check legacy_describe_contract_violation \
        python3 "$ACC_LIB_DIR/replslots_reports.py" describe --output "$describe_sanitized" --status 0
    acc_finish 1 feature_missing pg19_new_layout_and_requested_new_sort_missing
fi

acc_check feature_describe_contract_violation \
    python3 "$ACC_LIB_DIR/replslots_reports.py" describe --output "$describe_sanitized" --status 0 --feature
run_report new-19
new_sanitized="$(acc_sanitize_evidence new-19 "$ACC_TMP/new-19.raw")"
acc_check new_layout_contract_violation \
    python3 "$ACC_LIB_DIR/replslots_reports.py" same --output "$new_sanitized" \
    --status "$ACC_RUN_STATUS" --layout new
acc_hash new-19 "$new_sanitized"

for direction in old-to-new new-to-old; do
    for sort in mem_exceeded skip_reason stats_age; do
        name="mixed-$direction-$sort"
        cp "$ACC_TMP/mixed-$direction.tar" "$ACC_TMP/$name.tar"
        run_report "$name" -o "$sort"
        sanitized="$(acc_sanitize_evidence "$name" "$ACC_TMP/$name.raw")"
        acc_check "mixed_${direction}_${sort}_contract_violation" \
            python3 "$ACC_LIB_DIR/replslots_reports.py" mixed --output "$sanitized" \
            --status "$ACC_RUN_STATUS" --direction "$direction" --sort "$sort"
        acc_hash "$name" "$sanitized"
    done
done

for control in near-miss-name near-miss-order ncols-inflated ncols-understated pg14-new pg18-new; do
    name="invalid-$control"
    run_report "$name"
    status=$ACC_RUN_STATUS
    if [ "$status" -eq 124 ]; then
        acc_finish 1 expectation "invalid_${control}_report_hung"
    fi
    sanitized="$(acc_sanitize_evidence "$name" "$ACC_TMP/$name.raw")"
    acc_check "invalid_${control}_contract_violation" \
        python3 "$ACC_LIB_DIR/replslots_reports.py" invalid --output "$sanitized" \
        --status "$status" --control "$control"
    acc_hash "$name" "$sanitized"
done
acc_finish 0 pass complete
