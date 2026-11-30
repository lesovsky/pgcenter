#!/usr/bin/env python3
"""Machine-check published image, workflow, apt, and full-CI evidence for acc019."""

import argparse
import json
import re
import sys
from pathlib import Path

TARGETED = "go test -race -v ./internal/query -run '^(TestStandbyFixtureReady|TestPgStatRecoveryStandby|TestReplicationSlotsStandby|TestOverviewReplicationStandby)$' -count=1"
IMAGE_RE = re.compile(r"^lesovsky/pgcenter-testing:0\.0\.12@(sha256:[0-9a-f]{64})$")
RUN_RE = re.compile(r"^https://github\.com/lesovsky/pgcenter/actions/runs/[0-9]+(?:/attempts/[0-9]+)?$")


def require(condition, message):
    if not condition:
        raise ValueError(message)


def refs(repo):
    result = []
    for name in ("default.yml", "release.yml"):
        text = (Path(repo) / ".github/workflows" / name).read_text(encoding="utf-8")
        found = re.findall(r"^\s*container:\s*(\S+)\s*$", text, re.MULTILINE)
        require(len(found) == 1, f"{name} must have exactly one test container")
        result.append(found[0])
    return result


def classify(repo):
    found = refs(repo)
    if found == ["lesovsky/pgcenter-testing:0.0.11", "lesovsky/pgcenter-testing:0.0.11"]:
        print("base")
        return
    match = IMAGE_RE.fullmatch(found[0])
    require(match and found[1] == found[0], "workflow image refs are neither pre-feature nor one pinned 0.0.12 digest")
    print(f"feature {match.group(1)}")


def pins(repo, digest):
    expected = f"lesovsky/pgcenter-testing:0.0.12@{digest}"
    require(re.fullmatch(r"sha256:[0-9a-f]{64}", digest), "approved digest is malformed")
    require(refs(repo) == [expected, expected], "workflow tag@digest pins differ from approved evidence")
    for name in ("default.yml", "release.yml"):
        text = (Path(repo) / ".github/workflows" / name).read_text(encoding="utf-8")
        require(TARGETED in text, f"exact targeted standby step missing from {name}")
    print("workflow_pins=pass tag=0.0.12 targeted_step=exact")


def registry(path, digest):
    text = Path(path).read_text(encoding="utf-8")
    expected = f"lesovsky/pgcenter-testing:0.0.12@{digest}"
    require(expected in text, "maintainer registry evidence does not contain the exact published tag@digest")
    require("<maintainer" not in text and "sha256:..." not in text, "placeholder registry evidence")
    print("registry_evidence=pass published_digest=true")


def apt(path):
    text = Path(path).read_text(encoding="utf-8")
    require("postgresql-19" in text and "apt.postgresql.org" in text, "PG19 stable apt evidence is incomplete")
    require(not re.search(r"(?i)pgdg-testing|~beta|\bbeta[0-9]*\b", text), "beta source/package remains in apt evidence")
    candidate = re.search(r"postgresql-19:\n(?:.*\n)*?\s*Candidate:\s*([^\s]+)", text)
    installed = re.search(r"(?m)^(?:Setting up postgresql-19\b|postgresql-19 is already the newest version)", text)
    require((candidate and candidate.group(1) != "(none)") or installed, "no installed/candidate stable PG19 package evidence")
    print("apt_evidence=pass postgresql19=stable beta_source=false")


def run_url(value):
    require(RUN_RE.fullmatch(value), "CI run URL is not a canonical pgcenter Actions run")
    print("ci_run_url=valid")


def release(repo):
    text = (Path(repo) / ".github/workflows/release.yml").read_text(encoding="utf-8")
    match = re.search(r"(?ms)^  release:\s*\n(.*?)(?=^  [a-zA-Z0-9_-]+:\s*\n|\Z)", text)
    require(match, "release job missing")
    block = match.group(1)
    needs = None
    inline = re.search(r"^\s*needs:\s*\[([^]]+)\]", block, re.MULTILINE)
    if inline:
        needs = {item.strip() for item in inline.group(1).split(",")}
    else:
        multiline = re.search(r"(?m)^\s*needs:\s*\n((?:\s+-\s*[a-zA-Z0-9_-]+\s*\n?)+)", block)
        if multiline:
            needs = set(re.findall(r"-\s*([a-zA-Z0-9_-]+)", multiline.group(1)))
    require(needs is not None and {"test", "docker-smoke"}.issubset(needs), "release must need test and docker-smoke")
    print("release_dependencies=pass needs=test,docker-smoke")


def full_ci(log, summary, url, digest):
    require(RUN_RE.fullmatch(url), "invalid full-CI run URL")
    data = json.loads(Path(summary).read_text(encoding="utf-8"))
    expected_image = f"lesovsky/pgcenter-testing:0.0.12@{digest}"
    require(data.get("run_url") == url and data.get("image") == expected_image, "CI summary is not bound to run URL/digest")
    require(data.get("jobs", {}).get("test") == "success" and data.get("jobs", {}).get("docker-smoke") == "success",
            "same-run test/docker-smoke jobs are not both green")
    steps = data.get("steps", {})
    required = ("make test", "make lint", "vulnerability check", "make build", "testing/e2e.sh", "standby targeted", "docker build", "docker smoke")
    for name in required:
        require(steps.get(name) == "success", f"CI summary step {name} is not green")
    text = Path(log).read_text(encoding="utf-8")
    for token in ("make test", "make lint", "make build", "testing/e2e.sh", TARGETED,
                  "docker build --tag pgcenter:ci-smoke .", "docker run --rm pgcenter:ci-smoke pgcenter --version"):
        require(token in text, f"full CI log lacks {token}")
    require("make vuln" in text or "govulncheck ./..." in text, "full CI log lacks vulnerability check")
    for port in range(21914, 21920):
        require(str(port) in text, f"full CI log lacks PostgreSQL endpoint {port}")
    require(not re.search(r"(?m)^(?:##\[error\]|FAIL(?:\s|$)|Process completed with exit code [1-9])", text),
            "full CI log contains a failure")
    print("full_ci=pass quality/e2e/targeted/docker=true digest_bound=true")


def main():
    parser = argparse.ArgumentParser()
    sub = parser.add_subparsers(dest="command", required=True)
    for name in ("classify", "pins", "release"):
        command = sub.add_parser(name)
        command.add_argument("--repo", required=True)
        if name == "pins":
            command.add_argument("--digest", required=True)
    registry_parser = sub.add_parser("registry")
    registry_parser.add_argument("--evidence", required=True)
    registry_parser.add_argument("--digest", required=True)
    apt_parser = sub.add_parser("apt")
    apt_parser.add_argument("--evidence", required=True)
    url_parser = sub.add_parser("run-url")
    url_parser.add_argument("--url", required=True)
    ci = sub.add_parser("full-ci")
    ci.add_argument("--log", required=True)
    ci.add_argument("--summary", required=True)
    ci.add_argument("--url", required=True)
    ci.add_argument("--digest", required=True)
    args = parser.parse_args()
    if args.command == "classify":
        classify(args.repo)
    elif args.command == "pins":
        pins(args.repo, args.digest)
    elif args.command == "release":
        release(args.repo)
    elif args.command == "registry":
        registry(args.evidence, args.digest)
    elif args.command == "apt":
        apt(args.evidence)
    elif args.command == "run-url":
        run_url(args.url)
    else:
        full_ci(args.log, args.summary, args.url, args.digest)
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (OSError, ValueError, KeyError, TypeError, json.JSONDecodeError) as error:
        print(f"infrastructure evidence rejected: {error}", file=sys.stderr)
        raise SystemExit(1)
