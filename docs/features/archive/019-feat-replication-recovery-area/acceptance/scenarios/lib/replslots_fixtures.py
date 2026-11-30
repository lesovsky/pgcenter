#!/usr/bin/env python3
"""Generate and reopen deterministic old/new/mixed replslots recording archives."""

import argparse
import datetime as dt
import io
import json
import re
import sys
import tarfile
from pathlib import Path

OLD = [
    "slot_name", "slot_type", "active", "wal_status", "retained,KiB", "safe,KiB",
    "spill_txns", "spill_count", "spill,KiB", "stream_txns", "stream_count", "stream,KiB",
    "total_txns", "total,KiB", "stats_age",
]
NEW = OLD[:-1] + ["mem_exceeded", "slotsync_skips", "skip_age", "skip_reason", "stats_age"]
META_COLS = [
    "version", "version_num", "track_commit_timestamp", "max_connections",
    "autovacuum_max_workers", "recovery", "start_time_unix",
]
BASE = dt.datetime(2026, 6, 1, 10, 0, 0)
NAME_RE = re.compile(r"^(meta|sysinfo|replslots)\.(\d{8}T\d{6}\.\d{3})\.json$")
IDENTITIES = ["acc019_alpha", "acc019_zulu"]
INVALID = ("near-miss-name", "near-miss-order", "ncols-inflated", "ncols-understated", "pg14-new", "pg18-new")


def cell(value):
    return {"String": "" if value is None else str(value), "Valid": value is not None}


def result(cols, rows):
    return {
        "Values": [[cell(value) for value in row] for row in rows],
        "Cols": cols.copy(),
        "Ncols": len(cols),
        "Nrows": len(rows),
        "Valid": True,
    }


def metadata(version):
    return result(META_COLS, [[f"{version // 10000}.0", version, "off", "100", "3", "false", "1780308000000000e-6"]])


def delta(column, row):
    if column == 14:
        return (190, 91)[row]
    return (column - 5) * 10 + row


def row(layout, tick, row_index):
    cols = NEW if layout == "new" else OLD
    values = [IDENTITIES[row_index], "logical", "true", "reserved"]
    retained = (1024, 2048) if layout == "old" else (4096, 3072)
    values += [retained[row_index], 0]
    for column in range(6, 16 if layout == "new" else 14):
        values.append((row_index + 1) * 100000 + column * 1000 + tick * delta(column, row_index))
    if layout == "new":
        values += [f"00:00:{30 + tick + row_index * 10:02d}", ("zulu_reason_", "alpha_reason_")[row_index] + str(tick)]
    if layout == "old":
        ages = (f"1 day 00:00:{10 + tick:02d}", f"00:00:{20 + tick:02d}")
    else:
        ages = (f"00:00:{10 + tick:02d}", f"1 day 00:00:{20 + tick:02d}")
    values.append(ages[row_index])
    if len(values) != len(cols):
        raise ValueError("internal fixture row width mismatch")
    return values


def ticks_for(args):
    if args.kind == "old":
        if args.version not in (140000, 190000):
            raise ValueError("old archive version must be 140000 or 190000")
        return [{"version": args.version, "layout": "old", "res": result(OLD, [row("old", tick, r) for r in range(2)])} for tick in range(2)]
    if args.kind == "new":
        return [{"version": 190000, "layout": "new", "res": result(NEW, [row("new", tick, r) for r in range(2)])} for tick in range(2)]
    if args.kind == "mixed":
        if args.direction not in ("old-to-new", "new-to-old"):
            raise ValueError("mixed archive needs a direction")
        layouts = ["old", "old", "new", "new"] if args.direction == "old-to-new" else ["new", "new", "old", "old"]
        return [{"version": 190000, "layout": layouts[tick], "res": result(NEW if layouts[tick] == "new" else OLD, [row(layouts[tick], tick, r) for r in range(2)])} for tick in range(4)]
    if args.kind == "invalid":
        if args.invalid not in INVALID:
            raise ValueError("invalid control kind is required")
        version = 140000 if args.invalid == "pg14-new" else 180000 if args.invalid == "pg18-new" else 190000
        ticks = [{"version": version, "layout": "new", "res": result(NEW, [row("new", tick, r) for r in range(2)])} for tick in range(2)]
        for tick in ticks:
            res = tick["res"]
            if args.invalid == "near-miss-name":
                res["Cols"][14] = "mem_exceeded_count"
            elif args.invalid == "near-miss-order":
                res["Cols"][17], res["Cols"][18] = res["Cols"][18], res["Cols"][17]
            elif args.invalid == "ncols-inflated":
                res["Ncols"] = 20
            elif args.invalid == "ncols-understated":
                res["Ncols"] = 18
        return ticks
    raise ValueError(args.kind)


def timestamp(index):
    return (BASE + dt.timedelta(seconds=index)).strftime("%Y%m%dT%H%M%S.000")


def entries_for(ticks):
    entries = {}
    for index, tick in enumerate(ticks):
        stamp = timestamp(index)
        entries[f"meta.{stamp}.json"] = metadata(tick["version"])
        entries[f"replslots.{stamp}.json"] = tick["res"]
        entries[f"sysinfo.{stamp}.json"] = {"ticks": 100, "cpu_count": 4}
    return entries


def encode(value):
    return json.dumps(value, separators=(",", ":"), ensure_ascii=True).encode("utf-8")


def generate(path, ticks):
    with tarfile.open(path, "w", format=tarfile.PAX_FORMAT) as archive:
        for name, value in entries_for(ticks).items():
            payload = encode(value)
            info = tarfile.TarInfo(name)
            info.size = len(payload)
            info.mode = 0o600
            info.mtime = int(BASE.replace(tzinfo=dt.timezone.utc).timestamp())
            archive.addfile(info, io.BytesIO(payload))


def read_archive(path):
    actual = {}
    with tarfile.open(path, "r:*") as archive:
        members = archive.getmembers()
        for member in members:
            if not member.isfile() or not NAME_RE.fullmatch(member.name) or member.name in actual:
                raise ValueError("unsafe, malformed, or duplicate archive member")
            stream = archive.extractfile(member)
            if stream is None:
                raise ValueError("unreadable archive member")
            actual[member.name] = json.loads(stream.read())
    return actual


def validate(path, ticks, invalid=None):
    expected = entries_for(ticks)
    actual = read_archive(path)
    if actual != expected:
        raise ValueError("archive members or payloads do not match the deterministic model")
    for index, tick in enumerate(ticks):
        recorded = actual[f"replslots.{timestamp(index)}.json"]
        if recorded["Nrows"] != 2 or len(recorded["Values"]) != 2:
            raise ValueError("fixture must contain two rows per sample")
        if any(len(row) != len(recorded["Cols"]) for row in recorded["Values"]):
            raise ValueError("ragged PGresult values")
        if invalid in ("ncols-inflated", "ncols-understated"):
            if recorded["Ncols"] == len(recorded["Cols"]):
                raise ValueError("dimension control was normalized")
        elif recorded["Ncols"] != len(recorded["Cols"]):
            raise ValueError("unexpected declared-dimension mismatch")
        for row_index in range(2):
            values = recorded["Values"][row_index]
            if values[0]["String"] != IDENTITIES[row_index]:
                raise ValueError("row identity/order changed")
            for column in range(6, 16 if tick["layout"] == "new" else 14):
                wanted = (row_index + 1) * 100000 + column * 1000 + index * delta(column, row_index)
                if values[column] != cell(wanted):
                    raise ValueError("counter model is not discriminating")
    return len(actual)


def parse_args():
    parser = argparse.ArgumentParser()
    sub = parser.add_subparsers(dest="command", required=True)
    for name in ("generate", "validate"):
        command = sub.add_parser(name)
        command.add_argument("--archive", required=True)
        command.add_argument("--kind", choices=("old", "new", "mixed", "invalid"), required=True)
        command.add_argument("--version", type=int)
        command.add_argument("--direction")
        command.add_argument("--invalid", choices=INVALID)
    bounds = sub.add_parser("bounds")
    bounds.add_argument("--archive", required=True)
    return parser.parse_args()


def main():
    args = parse_args()
    if args.command == "bounds":
        stamps = [dt.datetime.strptime(match.group(2), "%Y%m%dT%H%M%S.%f") for name in read_archive(args.archive) if (match := NAME_RE.fullmatch(name))]
        if not stamps:
            raise ValueError("archive has no time bounds")
        print((min(stamps) - dt.timedelta(seconds=1)).strftime("%Y-%m-%d %H:%M:%S"))
        print((max(stamps) + dt.timedelta(seconds=1)).strftime("%Y-%m-%d %H:%M:%S"))
        return 0
    ticks = ticks_for(args)
    if args.command == "generate":
        generate(args.archive, ticks)
    count = validate(args.archive, ticks, args.invalid if args.kind == "invalid" else None)
    print(f"replslots_fixture=valid kind={args.kind} ticks={len(ticks)} members={count} invalid={args.invalid or '-'}")
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (OSError, ValueError, KeyError, IndexError, TypeError, json.JSONDecodeError, tarfile.TarError) as error:
        print(f"replslots fixture rejected: {type(error).__name__}: {error}", file=sys.stderr)
        raise SystemExit(2)
