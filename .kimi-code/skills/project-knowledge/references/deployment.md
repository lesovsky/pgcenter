# pgcenter — Deployment & Release

## Release Process

1. All work merged to `master` via squash PRs from `develop`
2. Create and push tag: `git tag vX.Y.Z && git push origin vX.Y.Z`
3. Push master to release branch: `git push origin master:release`
4. `release.yml` workflow triggers automatically

## Release Workflow (.github/workflows/release.yml)

Triggered by push to `release` branch. Three jobs:

**test** — runs the full test suite in the digest-pinned
`lesovsky/pgcenter-testing:0.0.12@sha256:841bfa54fc3c444532d5849043df130304b8d8ed11ce35229523f27d2d3860b2`
container:
- Go 1.26.10 (cached), module cache, lint tools cache
- `make lint` + `govulncheck ./...` + `make test` + `make build` + e2e tests
- a separate verbose, race-enabled run of `TestStandbyFixtureReady`, `TestPgStatRecoveryStandby`,
  `TestReplicationSlotsStandby`, and `TestOverviewReplicationStandby`

**docker-smoke** — builds the production `Dockerfile` on the host and runs
`docker run --rm pgcenter:ci-smoke pgcenter --version`.

**release** — runs only after both `test` and `docker-smoke` pass:
- `docker/login-action@v3` with `DOCKER_USERNAME` / `DOCKER_PASSWORD` secrets
- `goreleaser/goreleaser-action@v6` creates GitHub Release + pushes Docker image

## GoReleaser (.goreleaser.yml)

Builds for `linux/amd64` and `linux/arm64`.
Produces: `.tar.gz` archives, `.deb`, `.rpm`, `.apk` packages, `checksums.txt`.
Docker image pushed to `lesovsky/pgcenter:vX.Y.Z` and `:latest`.

## CI (default.yml)

Triggered on every push. Same container, tooling, quality/E2E steps and targeted standby tests as the
release test job, plus the same host Docker build/`--version` smoke job.
Container: `lesovsky/pgcenter-testing:0.0.12@sha256:841bfa54fc3c444532d5849043df130304b8d8ed11ce35229523f27d2d3860b2`

The publication and full CI gate are evidenced by Task 07's minimized registry, apt, CI and named-test
artifacts and by https://github.com/lesovsky/pgcenter/actions/runs/46253331370. The saved evidence
shows stable `postgresql-19` `19.0-2.pgdg22.04+1`, no beta source, green quality/E2E/Docker jobs, and
one RUN/PASS with no SKIP for each named standby test.

## Test Container (lesovsky/pgcenter-testing)

Source: `testing/Dockerfile`. Current version: `0.0.12`, published at the digest above.
Contains: Ubuntu 22.04, PostgreSQL 14–19 with `plperlu` + CPAN modules. PostgreSQL 19 was released on
2026-11-19 and is installed from stable `jammy-pgdg main`; the former `pgdg-testing` source is absent.
Clusters created via `pg_createcluster` (Ubuntu 22.04 Docker doesn't auto-init).
Primary ports: PG14=21914, PG15=21915, PG16=21916, PG17=21917, PG18=21918, PG19=21919.
A separate PG19 standby uses `127.0.0.1:22919`, database `pgcenter_fixtures`. Preparation requires
recovery plus non-NULL received WAL and verifies that its listener and every host HBA rule are
loopback-only. The six primary endpoints and their existing test sequence are unchanged.

The standby's loopback address belongs to the container network namespace. Host port publishing cannot
bridge host loopback to a container-loopback-only listener, so standby tests/clients must run inside
that namespace; the acceptance harness uses in-container clients over the isolated bridge network.
Do not substitute host networking on a non-isolated host: the pre-existing primary fixtures listen on
all addresses and trust host connections.

To rebuild and push:
```
docker build -t lesovsky/pgcenter-testing:X.Y.Z testing/
docker push lesovsky/pgcenter-testing:X.Y.Z
```
Then record the maintainer-published digest and update the identical `tag@sha256:digest` reference in
both `default.yml` and `release.yml`. A local build or mutable tag alone is not publication evidence.

## GitHub Secrets Required

| Secret | Purpose |
|--------|---------|
| `DOCKER_USERNAME` | DockerHub login |
| `DOCKER_PASSWORD` | DockerHub password |
| `GITHUB_TOKEN` | Auto-provided by GitHub Actions for release creation |

## Docker Image (lesovsky/pgcenter)

Built from `Dockerfile` (two-stage: `golang:1.26.10-alpine` → `alpine:3.21`).
Published on release to DockerHub as `lesovsky/pgcenter:vX.Y.Z` and `:latest`.

Usage:
```
docker pull lesovsky/pgcenter:latest
docker run -it --rm lesovsky/pgcenter:latest pgcenter top -h <host> -U <user> -d <db>
```
