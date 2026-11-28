#!/usr/bin/env bash
# kind: new
# covers: AC-6, AC-7, AC-8, AC-9, AC-10, AC-11, AC-12
# base_checkpoint: subscription_screen_unavailable
# Validate real subscription catalogs first; feature mode also drives fresh-binary subname filtering in tmux.

set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/lib/common.sh"
acc_init SC-2
trap 'acc_on_exit $?' EXIT

subscription_cleanup_port() {
    local port="$1"
    set +e
    if [ -f "$ACC_TMP/subscription-${port}-b-created" ]; then
        acc_psql "$port" -c 'DROP SUBSCRIPTION pgcenter_019_sub_b' >/dev/null 2>&1
        rm -f "$ACC_TMP/subscription-${port}-b-created"
    fi
    if [ -f "$ACC_TMP/subscription-${port}-a-created" ]; then
        acc_psql "$port" -c 'DROP SUBSCRIPTION IF EXISTS pgcenter_019_sub_a; DROP SUBSCRIPTION IF EXISTS pgcenter_019_sub_a_renamed' >/dev/null 2>&1
        rm -f "$ACC_TMP/subscription-${port}-a-created"
    fi
    if [ -f "$ACC_TMP/subscription-${port}-role-created" ]; then
        acc_psql "$port" -c 'DROP ROLE pgcenter_019_accept_plain' >/dev/null 2>&1
        rm -f "$ACC_TMP/subscription-${port}-role-created"
    fi
    set -e
}

scenario_cleanup() {
    local port
    for port in 21915 21916 21917 21918 21919; do
        if [ -n "$ACC_CONTAINER" ]; then
            subscription_cleanup_port "$port"
        fi
    done
}

subscription_setup_port() {
    local port="$1"
    local collisions
    if ! collisions="$(acc_psql "$port" -c "SELECT (SELECT count(*) FROM pg_roles WHERE rolname = 'pgcenter_019_accept_plain') + (SELECT count(*) FROM pg_subscription WHERE subname IN ('pgcenter_019_sub_a','pgcenter_019_sub_b','pgcenter_019_sub_a_renamed'))")"; then
        acc_finish 2 environment "subscription_catalog_probe_${port}_failed"
    fi
    if [ "$collisions" != 0 ]; then
        acc_finish 2 fixture "subscription_fixture_collision_${port}"
    fi
    if ! acc_psql "$port" -c 'CREATE ROLE pgcenter_019_accept_plain LOGIN NOSUPERUSER' >"$ACC_TMP/role-${port}.log" 2>&1; then
        acc_finish 2 fixture "ordinary_role_create_${port}_failed"
    fi
    : >"$ACC_TMP/subscription-${port}-role-created"
    local conninfo="host=127.0.0.1 port=${port} dbname=pgcenter_fixtures user=postgres connect_timeout=1"
    if ! acc_psql "$port" -c "CREATE SUBSCRIPTION pgcenter_019_sub_a CONNECTION '${conninfo}' PUBLICATION pgcenter_019_pub WITH (connect=false, slot_name=NONE)" >"$ACC_TMP/sub-a-${port}.log" 2>&1; then
        acc_finish 2 fixture "subscription_a_create_${port}_failed"
    fi
    : >"$ACC_TMP/subscription-${port}-a-created"
    if ! acc_psql "$port" -c "CREATE SUBSCRIPTION pgcenter_019_sub_b CONNECTION '${conninfo}' PUBLICATION pgcenter_019_pub WITH (connect=false, slot_name=NONE)" >"$ACC_TMP/sub-b-${port}.log" 2>&1; then
        acc_finish 2 fixture "subscription_b_create_${port}_failed"
    fi
    : >"$ACC_TMP/subscription-${port}-b-created"

    local membership
    membership="$(acc_psql "$port" -c "SELECT NOT pg_has_role('pgcenter_019_accept_plain','pg_monitor','MEMBER')")"
    if [ "$membership" != t ]; then
        acc_finish 2 fixture "ordinary_role_has_monitor_${port}"
    fi
    local rows
    if ! rows="$(timeout 20 psql -h 127.0.0.1 -p "$port" -U pgcenter_019_accept_plain -d pgcenter_fixtures \
        -X -v ON_ERROR_STOP=1 -qAtc "SELECT string_agg(subname, ',' ORDER BY subname) FROM pg_stat_subscription_stats WHERE subname IN ('pgcenter_019_sub_a','pgcenter_019_sub_b')")"; then
        acc_finish 2 fixture "ordinary_role_subscription_query_${port}_failed"
    fi
    if [ "$rows" != 'pgcenter_019_sub_a,pgcenter_019_sub_b' ]; then
        acc_finish 2 fixture "subscription_rows_${port}_mismatch"
    fi
    local before after
    before="$(acc_psql "$port" -c "SELECT oid FROM pg_subscription WHERE subname = 'pgcenter_019_sub_a'")"
    if ! acc_psql "$port" -c 'ALTER SUBSCRIPTION pgcenter_019_sub_a RENAME TO pgcenter_019_sub_a_renamed' >"$ACC_TMP/rename-${port}.log" 2>&1; then
        acc_finish 2 fixture "subscription_rename_${port}_failed"
    fi
    after="$(acc_psql "$port" -c "SELECT oid FROM pg_subscription WHERE subname = 'pgcenter_019_sub_a_renamed'")"
    if [ -z "$before" ] || [ "$before" != "$after" ]; then
        acc_finish 2 fixture "subscription_oid_${port}_changed"
    fi
    if ! acc_psql "$port" -c 'ALTER SUBSCRIPTION pgcenter_019_sub_a_renamed RENAME TO pgcenter_019_sub_a' >"$ACC_TMP/rename-back-${port}.log" 2>&1; then
        acc_finish 2 fixture "subscription_rename_back_${port}_failed"
    fi
    printf 'ACC_OBSERVATION name=subscription_fixture_%s rows=2 ordinary_role=pass oid_stable=true\n' "$port"
}

acc_require_tools docker go psql pg_isready python3 timeout sha256sum awk seq sleep grep
acc_start_environment
acc_build_current "$ACC_TMP/pgcenter"
cd "$ACC_REPO_ROOT"

for port in 21915 21916 21917 21918 21919; do
    subscription_setup_port "$port"
done
for port in 21915 21916 21917 21918 21919; do
    subscription_cleanup_port "$port"
done

stats="$ACC_TMP/subscription-stats.raw"
acc_run "$stats" 300 go test -race -v ./internal/query -run '^TestAcceptanceSubscriptionStats$' -count=1
stats_status=$ACC_RUN_STATUS
stats_sanitized="$(acc_sanitize_evidence subscription-stats "$stats")"
if ! acc_probe_tests "$stats_sanitized" "$stats_status" TestAcceptanceSubscriptionStats >"$ACC_TMP/stats.counts"; then
    acc_finish 2 environment subscription_stats_probe_failed
fi
sort="$ACC_TMP/subscription-sort.raw"
acc_run "$sort" 180 go test -race -v ./internal/stat -run '^TestAcceptanceSubscriptionSortFilter$' -count=1
sort_status=$ACC_RUN_STATUS
sort_sanitized="$(acc_sanitize_evidence subscription-sort "$sort")"
if ! acc_probe_tests "$sort_sanitized" "$sort_status" TestAcceptanceSubscriptionSortFilter >"$ACC_TMP/sort.counts"; then
    acc_finish 2 environment subscription_sort_probe_failed
fi
stats_runs="$(awk -F= '$1 == "TestAcceptanceSubscriptionStats" {print $2}' "$ACC_TMP/stats.counts")"
sort_runs="$(awk -F= '$1 == "TestAcceptanceSubscriptionSortFilter" {print $2}' "$ACC_TMP/sort.counts")"
if [ "$stats_runs" = 0 ] && [ "$sort_runs" = 0 ]; then
    acc_finish 1 feature_missing subscription_screen_unavailable
fi
if [ "$stats_runs" != 1 ] || [ "$sort_runs" != 1 ]; then
    acc_finish 1 expectation partial_subscription_acceptance_tests
fi
acc_named_tests subscription_stats_contract_violation "$stats_sanitized" "$stats_status" TestAcceptanceSubscriptionStats
acc_named_tests subscription_sort_contract_violation "$sort_sanitized" "$sort_status" TestAcceptanceSubscriptionSortFilter

subscription_setup_port 21919
if ! timeout 300 docker exec "$ACC_CONTAINER" /bin/bash -c 'apt-get update && apt-get install -y tmux' \
    >"$ACC_TMP/tmux-install.log" 2>&1; then
    acc_emit_sanitized_log tmux-install "$ACC_TMP/tmux-install.log"
    acc_finish 2 environment container_tmux_install_failed
fi
ACC_TMUX_SESSION="acc019-subscription-$$-${RANDOM}"
if ! timeout 20 docker exec --env TERM=xterm-256color "$ACC_CONTAINER" \
    tmux new-session -d -s "$ACC_TMUX_SESSION" -x 190 -y 52 \
    '/acc019/pgcenter top -h 127.0.0.1 -p 21919 -U postgres -d pgcenter_fixtures' \
    >"$ACC_TMP/tmux-start.log" 2>&1; then
    acc_finish 2 environment subscription_tmux_start_failed
fi
sleep 3
timeout 15 docker exec "$ACC_CONTAINER" tmux send-keys -t "$ACC_TMUX_SESSION" o
sleep 2
timeout 15 docker exec "$ACC_CONTAINER" tmux send-keys -t "$ACC_TMUX_SESSION" o
sleep 3
timeout 15 docker exec "$ACC_CONTAINER" tmux capture-pane -t "$ACC_TMUX_SESSION" -p >"$ACC_TMP/subscription-before.txt"
if ! grep -q 'subname' "$ACC_TMP/subscription-before.txt" || \
    ! grep -q 'pgcenter_019_sub_a' "$ACC_TMP/subscription-before.txt" || \
    ! grep -q 'pgcenter_019_sub_b' "$ACC_TMP/subscription-before.txt"; then
    acc_finish 1 expectation subscription_screen_rows_not_observed
fi
timeout 15 docker exec "$ACC_CONTAINER" tmux send-keys -t "$ACC_TMUX_SESSION" Left Left
sleep 2
timeout 15 docker exec "$ACC_CONTAINER" tmux send-keys -t "$ACC_TMUX_SESSION" '/'
timeout 15 docker exec "$ACC_CONTAINER" tmux send-keys -t "$ACC_TMUX_SESSION" 'pgcenter_019_sub_a'
timeout 15 docker exec "$ACC_CONTAINER" tmux send-keys -t "$ACC_TMUX_SESSION" Enter
sleep 3
timeout 15 docker exec "$ACC_CONTAINER" tmux capture-pane -t "$ACC_TMUX_SESSION" -p >"$ACC_TMP/subscription-filtered.txt"
filtered_sanitized="$(acc_sanitize_evidence subscription-filtered "$ACC_TMP/subscription-filtered.txt")"
if ! grep -Eq '^[[:space:]]*pgcenter_019_sub_a[[:space:]]' "$filtered_sanitized"; then
    acc_finish 1 expectation subscription_filter_matching_row_missing
fi
if grep -q 'pgcenter_019_sub_b' "$filtered_sanitized"; then
    acc_finish 1 expectation subscription_filter_did_not_exclude_other_row
fi
acc_hash subscription_stats "$stats_sanitized"
acc_hash subscription_sort_filter "$sort_sanitized"
acc_hash subscription_terminal_filter "$filtered_sanitized"
acc_finish 0 pass complete
