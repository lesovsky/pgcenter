#!/usr/bin/env python3
"""Independent structural assertions for public replslots report/describe output."""

import argparse
import datetime as dt
import re
import sys
from pathlib import Path

OLD = [
    "slot_name", "slot_type", "active", "wal_status", "retained,KiB", "safe,KiB",
    "spill_txns", "spill_count", "spill,KiB", "stream_txns", "stream_count", "stream,KiB",
    "total_txns", "total,KiB", "stats_age",
]
NEW = OLD[:-1] + ["mem_exceeded", "slotsync_skips", "skip_age", "skip_reason", "stats_age"]
BASE = dt.datetime(2026, 6, 1, 10, 0, 0)
HEADER = re.compile(r"\x1b\[37;1m(.*?)\x1b\[0m")
TIMESTAMP = re.compile(r"^(\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}), rate: ")
BAD = re.compile(r"(?i)panic|runtime error|traceback|diff failed|invalid (?:number|result)|decode .*failed|advance read position failed")
IDENTITIES = ["acc019_alpha", "acc019_zulu"]


class ProductMismatch(Exception):
    pass


class HarnessError(Exception):
    pass


def require(condition, message):
    if not condition:
        raise ProductMismatch(message)


def parse_report(text):
    samples = []
    header = None
    sample = None
    for line in text.splitlines():
        matches = list(HEADER.finditer(line))
        if matches:
            cells = [match.group(1) for match in matches]
            names = [value.rstrip() for value in cells]
            if not names or any(not name for name in names):
                raise HarnessError("malformed ANSI header")
            starts = []
            position = 0
            for value in cells:
                starts.append(position)
                position += len(value)
            header = {"cols": names, "widths": [len(value) for value in cells], "starts": starts}
            sample = None
            continue
        stamp = TIMESTAMP.match(line)
        if stamp:
            if header is None:
                raise HarnessError("sample without header")
            sample = {"timestamp": stamp.group(1), "header": header, "rows": []}
            samples.append(sample)
            continue
        if sample is None or not line or line.startswith("INFO:"):
            continue
        if BAD.search(line) or "zero or negative width" in line:
            sample = None
            continue
        values = []
        for index, start in enumerate(sample["header"]["starts"]):
            end = sample["header"]["starts"][index + 1] if index + 1 < len(sample["header"]["starts"]) else len(line)
            values.append(line[start:end].strip() if start < len(line) else "")
        sample["rows"].append(values)
    return samples


def tick_time(tick):
    return (BASE + dt.timedelta(seconds=tick)).strftime("%Y/%m/%d %H:%M:%S")


def clean(text, status):
    require(status == 0, f"report exited {status}")
    require(not BAD.search(text), "panic/parser/diff diagnostic in valid replay")
    require("zero or negative width" not in text, "alignment failure in valid replay")
    require("~" not in text, "truncated report value")


def expect_sample(samples, position, tick, layout):
    require(len(samples) > position, f"missing sample {position}")
    sample = samples[position]
    require(sample["timestamp"] == tick_time(tick), f"wrong timestamp for tick {tick}")
    require(sample["header"]["cols"] == (NEW if layout == "new" else OLD), f"wrong {layout} header")
    require(len(sample["rows"]) == 2, "both fixture rows must be present")
    require(sample["header"]["widths"][-1] == 34, "stats_age width was not recomputed")
    if layout == "new":
        index = sample["header"]["cols"].index("mem_exceeded")
        require(sample["header"]["widths"][index] == 14, "mem_exceeded width is stale")
    return sample


def delta(column, row):
    if column == 14:
        return (190, 91)[row]
    return (column - 5) * 10 + row


def row_map(sample):
    return {row[0]: row for row in sample["rows"]}


def expect_order(sample, layout, sort):
    if sort == "stats_age":
        wanted = ["acc019_alpha", "acc019_zulu"] if layout == "old" else ["acc019_zulu", "acc019_alpha"]
    elif sort in ("mem_exceeded", "skip_reason"):
        wanted = ["acc019_zulu", "acc019_alpha"] if layout == "old" else ["acc019_alpha", "acc019_zulu"]
    else:
        wanted = ["acc019_zulu", "acc019_alpha"] if layout == "old" else ["acc019_alpha", "acc019_zulu"]
    require([row[0] for row in sample["rows"]] == wanted, f"wrong {layout}/{sort or 'seed'} row order")


def expect_values(sample, tick, layout):
    rows = row_map(sample)
    last_counter = 15 if layout == "new" else 13
    for row_index, identity in enumerate(IDENTITIES):
        row = rows[identity]
        for column in range(6, last_counter + 1):
            require(row[column] == str(delta(column, row_index)),
                    f"wrong delta at column {column} for {identity}")
        retained = (1024, 2048) if layout == "old" else (4096, 3072)
        require(row[4] == str(retained[row_index]), "retained WAL was diffed")
        if layout == "new":
            require(row[16] == f"00:00:{30 + tick + row_index * 10:02d}", "skip_age was diffed")
            require(row[17] == ("zulu_reason_", "alpha_reason_")[row_index] + str(tick), "skip_reason was diffed")
        ages = (f"1 day 00:00:{10 + tick:02d}", f"00:00:{20 + tick:02d}") if layout == "old" else (f"00:00:{10 + tick:02d}", f"1 day 00:00:{20 + tick:02d}")
        require(row[-1] == ages[row_index], "stats_age was diffed or read at a stale index")


def same(args):
    text = Path(args.output).read_text(encoding="utf-8")
    clean(text, args.status)
    samples = parse_report(text)
    require(len(samples) == 1, "same-layout archive must print only its second sample")
    sample = expect_sample(samples, 0, 1, args.layout)
    expect_values(sample, 1, args.layout)
    expect_order(sample, args.layout, None)
    print(f"replay=pass same={args.layout} deltas={8 if args.layout == 'old' else 10} order=verified widths=verified")


def mixed(args):
    text = Path(args.output).read_text(encoding="utf-8")
    clean(text, args.status)
    samples = parse_report(text)
    require(len(samples) == 2, "mixed archive must suppress both first/boundary samples")
    first_layout, second_layout = ("old", "new") if args.direction == "old-to-new" else ("new", "old")
    first = expect_sample(samples, 0, 1, first_layout)
    second = expect_sample(samples, 1, 3, second_layout)
    expect_values(first, 1, first_layout)
    expect_values(second, 3, second_layout)
    expect_order(first, first_layout, args.sort)
    expect_order(second, second_layout, args.sort)
    print(f"replay=pass mixed={args.direction} sort={args.sort} boundary=baseline_only rows/headers/widths=verified")


def describe(args):
    require(args.status == 0, f"describe exited {args.status}")
    lines = Path(args.output).read_text(encoding="utf-8").splitlines()
    contracts = {
        "mem_exceeded": ("mem_exceeded_count", r"(?i)delta|per.interval|interval"),
        "slotsync_skips": ("slotsync_skip_count", r"(?i)delta|per.interval|interval"),
        "skip_age": ("slotsync_last_skip", r"(?i)snapshot|absolute|not.diff"),
        "skip_reason": ("slotsync_skip_reason", r"(?i)snapshot|absolute|not.diff"),
    }
    for name, (origin, semantics) in contracts.items():
        marked = [line for line in lines if line.startswith(f"- {name}\t")]
        if not args.feature:
            require(not marked, f"legacy describe unexpectedly contains {name}")
            continue
        require(len(marked) == 1, f"describe needs one {name} row")
        fields = [field for field in marked[0].split("\t") if field]
        require(len(fields) >= 3 and fields[1] == origin, f"wrong {name} origin")
        require(re.search(semantics, fields[2]), f"wrong {name} delta/snapshot semantics")
    require(any(line.startswith("- stats_age\t") for line in lines), "legacy stats_age description missing")
    print(f"describe=pass feature={args.feature} four_new_fields={args.feature}")


def invalid(args):
    text = Path(args.output).read_text(encoding="utf-8")
    require(args.status in (0, 1), f"invalid replay exited unexpectedly: {args.status}")
    require(not re.search(r"(?i)panic|runtime error|goroutine [0-9]+", text), "invalid replay panicked")
    require(not TIMESTAMP.search(text), "invalid replay emitted a report sample")
    require("acc019_alpha" not in text and "acc019_zulu" not in text, "invalid replay emitted report rows")
    diagnostic = any(
        "replslots" in line and re.search(r"(?i)invalid|unsupported|mismatch|layout|dimension|column|version|ncols", line)
        for line in text.splitlines()
    )
    require(diagnostic, "controlled replslots validation diagnostic missing")
    print(f"invalid_replay=pass control={args.control} pre_row_diagnostic=true exit_code_not_assumed=true")


def parse_args():
    parser = argparse.ArgumentParser()
    sub = parser.add_subparsers(dest="command", required=True)
    same_parser = sub.add_parser("same")
    same_parser.add_argument("--output", required=True)
    same_parser.add_argument("--status", type=int, required=True)
    same_parser.add_argument("--layout", choices=("old", "new"), required=True)
    mixed_parser = sub.add_parser("mixed")
    mixed_parser.add_argument("--output", required=True)
    mixed_parser.add_argument("--status", type=int, required=True)
    mixed_parser.add_argument("--direction", choices=("old-to-new", "new-to-old"), required=True)
    mixed_parser.add_argument("--sort", choices=("mem_exceeded", "skip_reason", "stats_age"), required=True)
    describe_parser = sub.add_parser("describe")
    describe_parser.add_argument("--output", required=True)
    describe_parser.add_argument("--status", type=int, required=True)
    describe_parser.add_argument("--feature", action="store_true")
    invalid_parser = sub.add_parser("invalid")
    invalid_parser.add_argument("--output", required=True)
    invalid_parser.add_argument("--status", type=int, required=True)
    invalid_parser.add_argument("--control", required=True)
    return parser.parse_args()


def main():
    args = parse_args()
    if args.command == "same":
        same(args)
    elif args.command == "mixed":
        mixed(args)
    elif args.command == "describe":
        describe(args)
    else:
        invalid(args)
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except ProductMismatch as error:
        print(f"report assertion failed: {error}", file=sys.stderr)
        raise SystemExit(1)
    except (HarnessError, OSError, ValueError, KeyError, IndexError) as error:
        print(f"report harness parsing failed: {type(error).__name__}", file=sys.stderr)
        raise SystemExit(2)
