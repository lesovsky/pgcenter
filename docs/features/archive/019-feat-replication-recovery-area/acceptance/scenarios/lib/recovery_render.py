#!/usr/bin/env python3
"""Independently validate the frozen recovery PGresult/render fixture."""

import argparse
import json
import sys
from pathlib import Path

COLS = [
    "source", "pause_state", "promote_triggered", "replayed_read", "replayed_end",
    "replayed_tli", "replay_end", "replay_end_tli", "last_xact_age", "chunk_age",
]
NULLABLE = tuple(range(3, 10))
BASE = ["Recovery", "not paused", "false", "0/100", "0/200", "1", "0/300", "1", "00:00:10", "00:00:20"]
PAUSE = ["pause requested", "paused", "not paused", "pause requested", "paused", "not paused", "pause requested", "paused"]
BOOLEAN = ["true", "false", "true", "false", "true", "false", "true", "false"]


def expected_rows():
    rows = [BASE]
    for offset, column in enumerate(NULLABLE):
        row = BASE.copy()
        row[1] = PAUSE[offset]
        row[2] = BOOLEAN[offset]
        row[column] = None
        rows.append(row)
    row = BASE.copy()
    row[1] = "paused"
    for column in NULLABLE:
        row[column] = None
    rows.append(row)
    return rows


def validate(path):
    document = json.loads(Path(path).read_text(encoding="utf-8"))
    if set(document) != {"Values", "Cols", "Ncols", "Nrows", "Valid"}:
        raise ValueError("fixture is not a production PGresult JSON object")
    if document["Cols"] != COLS or document["Ncols"] != 10 or document["Nrows"] != 9 or document["Valid"] is not True:
        raise ValueError("recovery fixture shape or ordered columns are invalid")
    expected = expected_rows()
    if len(document["Values"]) != len(expected):
        raise ValueError("recovery fixture row count is invalid")
    for index, (actual, wanted) in enumerate(zip(document["Values"], expected)):
        if len(actual) != 10:
            raise ValueError(f"row {index} is ragged")
        for column, (cell, value) in enumerate(zip(actual, wanted)):
            if set(cell) != {"String", "Valid"} or not isinstance(cell["String"], str) or not isinstance(cell["Valid"], bool):
                raise ValueError(f"row {index} column {column} is not sql.NullString JSON")
            required = {"String": value or "", "Valid": value is not None}
            if cell != required:
                raise ValueError(f"row {index} column {column} does not match the NULL/boolean matrix")
    print("recovery_fixture=valid rows=9 individual_nulls=7 all_null=true booleans=true,false pause_states=3")


def main():
    parser = argparse.ArgumentParser()
    sub = parser.add_subparsers(dest="command", required=True)
    validate_parser = sub.add_parser("validate")
    validate_parser.add_argument("--fixture", required=True)
    args = parser.parse_args()
    if args.command == "validate":
        validate(args.fixture)
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (OSError, ValueError, KeyError, TypeError, json.JSONDecodeError) as error:
        print(f"recovery fixture rejected: {type(error).__name__}", file=sys.stderr)
        raise SystemExit(2)
