#!/usr/bin/env python3
"""Strict, top-level Go test evidence checks; an empty -run match is never PASS."""

import argparse
import re
import sys
from pathlib import Path

PREFIX = r"(?:\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d+Z )?"
RUN = re.compile(r"^" + PREFIX + r"=== RUN   ([A-Za-z0-9_]+)$")
PASS = re.compile(r"^" + PREFIX + r"--- PASS: ([A-Za-z0-9_]+) \([0-9.]+s\)$")
SKIP = re.compile(r"^" + PREFIX + r"--- SKIP: ([A-Za-z0-9_]+) \([0-9.]+s\)$")
ANY_SKIP = re.compile(r"^" + PREFIX + r"\s*--- SKIP:")
FAILED = re.compile(r"^" + PREFIX + r"(?:FAIL|--- FAIL:|# )")


class EvidenceError(Exception):
    pass


def load(path):
    text = Path(path).read_text(encoding="utf-8", errors="strict")
    lines = text.splitlines()
    runs = [match.group(1) for line in lines if (match := RUN.match(line))]
    passes = [match.group(1) for line in lines if (match := PASS.match(line))]
    skips = [match.group(1) for line in lines if (match := SKIP.match(line))]
    return text, lines, runs, passes, skips


def require_package_success(text, lines, status):
    if status == 124:
        raise EvidenceError("go test timed out")
    if status != 0:
        raise EvidenceError(f"go test exited {status}")
    if any(FAILED.search(line) for line in lines):
        raise EvidenceError("go test output contains a failure")
    if not re.search(r"^" + PREFIX + r"ok\s+\S+", text, re.MULTILINE):
        raise EvidenceError("go test package success line is absent")


def main():
    parser = argparse.ArgumentParser()
    sub = parser.add_subparsers(dest="command", required=True)
    for name in ("require", "probe"):
        command = sub.add_parser(name)
        command.add_argument("--log", required=True)
        command.add_argument("--status", type=int, required=True)
        command.add_argument("--test", action="append", default=[], required=True)
        command.add_argument("--allow-other-skips", action="store_true")
    args = parser.parse_args()
    text, lines, runs, passes, skips = load(args.log)
    require_package_success(text, lines, args.status)
    if args.command == "probe":
        for name in args.test:
            print(f"{name}={runs.count(name)}")
        return 0
    if not args.allow_other_skips and any(ANY_SKIP.match(line) for line in lines):
        raise EvidenceError("SKIP evidence is forbidden for this acceptance run")
    for name in args.test:
        if runs.count(name) != 1:
            raise EvidenceError(f"{name} needs exactly one top-level RUN")
        if passes.count(name) != 1:
            raise EvidenceError(f"{name} needs exactly one top-level PASS")
        if skips.count(name) != 0:
            raise EvidenceError(f"{name} was skipped")
    print("go_test_evidence=pass tests=" + ",".join(args.test))
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (EvidenceError, OSError, UnicodeError) as error:
        print(f"go test evidence rejected: {error}", file=sys.stderr)
        raise SystemExit(1)
