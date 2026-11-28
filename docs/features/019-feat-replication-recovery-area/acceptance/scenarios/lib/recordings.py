#!/usr/bin/env python3
"""Validate public record output, report flags, and real tar membership."""

import argparse
import re
import sys
import tarfile
from pathlib import Path

INFO = re.compile(r"^INFO: ([a-z0-9_]+) is not recordable \(live TUI only\), skip recording it$")
NEW = {"recovery", "subscription"}
EXPECTED = {"autovacuum_scores", "recovery", "subscription"}


def require(condition, message):
    if not condition:
        raise ValueError(message)


def validate(args):
    text = Path(args.log).read_text(encoding="utf-8")
    lines = text.splitlines()
    named = [(line, match.group(1)) for line in lines if (match := INFO.match(line))]
    names = [name for _, name in named]
    require(len(names) == len(set(names)), "duplicate live-only INFO")
    require(names == sorted(names), "live-only INFO is not sorted by view name")
    require("autovacuum_scores" in names, "existing autovacuum_scores live-only exclusion missing")
    for line, name in named:
        require(not re.search(r"(?i)version|unsupported|not supported", line), f"false version attribution for {name}")
    for line in lines:
        if re.search(r"(?i)subscription|recovery", line):
            require(not re.search(r"(?i)ERROR|FATAL|failed|query.*(?:error|fail)|undefined (?:table|column)|does not exist", line),
                    "live-only query-attempt failure in record output")
            if INFO.match(line) is None:
                require(not re.search(r"(?i)unsupported|not supported|current version", line),
                        "new view exclusion attributed to version/support filtering")
    if args.mode == "base":
        require(not NEW.intersection(names), "base unexpectedly has a new live-only exclusion")
    elif args.mode == "feature":
        require(set(names) == EXPECTED, f"feature live-only names differ: {names}")

    counts = {"replslots": 0, "recovery": 0, "subscription": 0}
    with tarfile.open(args.archive, "r:*") as archive:
        for member in archive.getmembers():
            require(member.isfile() and "/" not in member.name and not member.name.startswith("."),
                    "unsafe or non-file recording member")
            prefix = member.name.split(".", 1)[0]
            if prefix in counts:
                counts[prefix] += 1
    require(counts["replslots"] == 2, "record must retain exactly two replslots samples")
    require(counts["recovery"] == 0 and counts["subscription"] == 0, "live-only tar entries exist")

    help_text = Path(args.help).read_text(encoding="utf-8")
    require("-L, --replslots" in help_text, "existing replslots report flag missing")
    require(not re.search(r"(?i)--(?:subscription|recovery)|pg_stat_subscription_stats|pg_stat_recovery", help_text),
            "new subscription/recovery report surface detected")
    print(f"record_contract=pass mode={args.mode} pg={args.version} replslots=2 live_only={','.join(names)}")


def main():
    parser = argparse.ArgumentParser()
    sub = parser.add_subparsers(dest="command", required=True)
    command = sub.add_parser("validate")
    command.add_argument("--mode", choices=("auto", "base", "feature"), required=True)
    command.add_argument("--version", type=int, required=True)
    command.add_argument("--log", required=True)
    command.add_argument("--archive", required=True)
    command.add_argument("--report-help", dest="help", required=True)
    args = parser.parse_args()
    validate(args)
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (OSError, ValueError, tarfile.TarError) as error:
        print(f"record assertion failed: {error}", file=sys.stderr)
        raise SystemExit(1)
