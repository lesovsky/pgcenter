### Development

Download the digest-pinned pgcenter-testing Docker image, run a container, publish the PostgreSQL
14–19 primary fixture ports, and start the environment preparation script.
```shell
$ docker pull lesovsky/pgcenter-testing:0.0.12@sha256:841bfa54fc3c444532d5849043df130304b8d8ed11ce35229523f27d2d3860b2
$ docker run --rm -p 127.0.0.1:21914:21914 -p 127.0.0.1:21915:21915 -p 127.0.0.1:21916:21916 -p 127.0.0.1:21917:21917 -p 127.0.0.1:21918:21918 -p 127.0.0.1:21919:21919 -ti lesovsky/pgcenter-testing:0.0.12@sha256:841bfa54fc3c444532d5849043df130304b8d8ed11ce35229523f27d2d3860b2 /bin/bash
# prepare-test-environment.sh
```

The primary endpoints remain `127.0.0.1:21914`–`21919`. Preparation also creates a PostgreSQL 19
standby at `127.0.0.1:22919`, but that address is deliberately confined to the container's network
namespace: its listener and host HBA rules are loopback-only. Docker `-p 22919:22919` publishing does
not make it reachable from the host, because host loopback and container loopback are different
namespaces. Run standby tests and direct standby clients inside the fixture container (as CI does),
or in another deliberately isolated process sharing that network namespace.

Do not use Docker host networking as a general workaround. The primary fixtures listen on all
addresses and use trust authentication for host connections; host networking on a non-isolated
machine can expose those disposable superuser fixtures. Keep the fixture on an isolated bridge
network and execute standby clients in its namespace instead.

Clone the repo.
```shell
$ git clone https://github.com/lesovsky/pgcenter
$ cd pgcenter
```

Before running tests or building, use Go 1.26 or newer. The `go.mod` toolchain directive selects Go 1.26.10.

Run checks.
```shell
$ make lint
$ make test
$ make vuln
```

Build.
```shell
$ make build
```

### Names convention
All statistics fields have to follow the naming convention. 
1. Add '_total' suffix to **cumulative** integer/float values:
    - `calls_total 12345` - Total number of calls.
    - `backends_total 123` - Current number of connected backends.


2. Add '_total' or '_age' (depends on value context) suffix to **cumulative** time values in human-readable format:
    - `exec_total 03:30:41` - Total time spent executing queries.
    - `stats_age 04:15:33` - Age of stats since last reset.
   

3. Don't use suffixes, for **rate** values:
    - `commits 123` - Number of commits per second.
    - `inserts 456` - Number of inserts per second.


4. Add unit for values measured in bytes, seconds or ratios:
    - `read,ms 10.00` - Number of milliseconds spent reading table.
    - `size_total,KiB 45.00` - Total size of something.
    - `processed,% 85.05` - Current ratio of something processed.


5. Use free form for fields with text values:
    - `database pgbench` - Name of database. 
