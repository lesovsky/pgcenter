#!/bin/bash

set -e

# Create clusters for versions that don't have one yet
for v in 14 15 16 17 18 19; do
  if ! pg_lsclusters | grep -q "^$v "; then
    pg_createcluster "$v" main
  fi
done

# Configure each cluster
for v in 14 15 16 17 18 19; do
  port="219${v}"
  datadir="/var/lib/postgresql/${v}/main"

  # Write runtime params into auto.conf (in data directory)
  cat >> "${datadir}/postgresql.auto.conf" << EOF
listen_addresses = '*'
port = ${port}
shared_buffers = 16MB
ssl = on
ssl_cert_file = '/etc/ssl/certs/ssl-cert-snakeoil.pem'
ssl_key_file = '/etc/ssl/private/ssl-cert-snakeoil.key'
logging_collector = on
log_directory = '/var/log/postgresql'
log_filename = 'postgresql-${v}.log'
track_io_timing = on
track_functions = all
shared_preload_libraries = 'pg_stat_statements'
# test-only: enables logical replication slots for integration tests; do NOT copy into production configs
wal_level = logical
EOF

  # Allow all local connections
  cat > "/etc/postgresql/${v}/main/pg_hba.conf" << EOF
local all all              trust
host all all 0.0.0.0/0 trust
# pg_basebackup opens a physical replication connection, which the 'all' database
# keyword above does not match; without these lines the basebackup progress screen
# cannot be exercised at all.
local replication all              trust
host replication all 0.0.0.0/0 trust
EOF
done

# The PG19 primary now has a WAL receiver, so the existing extended replication query needs commit timestamps.
echo "track_commit_timestamp = on" >> /var/lib/postgresql/19/main/postgresql.auto.conf

# Stable postgresql-common leaves the shared log directory root-owned in a fresh image.
install -d -m 0755 -o postgres -g postgres /var/log/postgresql

# Start all instances
for v in 14 15 16 17 18 19; do
  pg_ctlcluster "$v" main start
done

# Wait for all instances to be ready
for v in 14 15 16 17 18 19; do
  port="219${v}"
  until pg_isready -h 127.0.0.1 -p "$port" -U postgres -t 5 -q; do
    echo "Waiting for PostgreSQL $v on port $port..."
  done
done

# Install pgcenter schema
for v in 14 15 16 17 18 19; do
  port="219${v}"
  su - postgres -c "psql -h 127.0.0.1 -p $port -f /usr/local/testing/fixtures.sql"
done

# Roles used by standby tests must be replicated from the primary: CREATE/GRANT are not valid in recovery.
su - postgres -c "psql -h 127.0.0.1 -p 21919 -d pgcenter_fixtures -v ON_ERROR_STOP=1" << 'EOF'
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'pgcenter_019_monitor') THEN
    CREATE ROLE pgcenter_019_monitor NOLOGIN NOSUPERUSER;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'pgcenter_019_plain') THEN
    CREATE ROLE pgcenter_019_plain NOLOGIN NOSUPERUSER;
  END IF;
END
$$;
GRANT pg_monitor TO pgcenter_019_monitor;
EOF

# Create a Debian-compatible config skeleton, then replace its data directory with a same-major backup.
if ! pg_lsclusters | grep -q "^19 standby "; then
  pg_createcluster 19 standby --port=22919
fi
standby_datadir="/var/lib/postgresql/19/standby"
standby_confdir="/etc/postgresql/19/standby"
rm -rf "${standby_datadir}"
install -d -m 0700 -o postgres -g postgres "${standby_datadir}"
su - postgres -c "/usr/lib/postgresql/19/bin/pg_basebackup -h 127.0.0.1 -p 21919 -U postgres -D ${standby_datadir} -R -X stream -c fast --no-password"

cat >> "${standby_datadir}/postgresql.auto.conf" << EOF
listen_addresses = '127.0.0.1'
port = 22919
log_filename = 'postgresql-19-standby.log'
EOF

cat > "${standby_confdir}/pg_hba.conf" << EOF
local all all                 trust
host  all all 127.0.0.1/32    trust
host  all all ::1/128         trust
EOF

pg_ctlcluster 19 standby start

# A listening socket is not sufficient: the fixture must be in recovery and have received WAL.
standby_ready=0
for _ in $(seq 1 60); do
  standby_state=$(psql -h 127.0.0.1 -p 22919 -U postgres -d pgcenter_fixtures -Atqc \
    "SELECT pg_is_in_recovery() AND pg_last_wal_receive_lsn() IS NOT NULL" 2>/dev/null || true)
  if [[ "${standby_state}" == "t" ]]; then
    standby_ready=1
    break
  fi
  sleep 1
done
if [[ "${standby_ready}" -ne 1 ]]; then
  echo "PostgreSQL 19 standby did not enter recovery with received WAL within 60 seconds" >&2
  exit 1
fi

standby_listener=$(psql -h 127.0.0.1 -p 22919 -U postgres -d pgcenter_fixtures -Atqc "SHOW listen_addresses")
standby_hba_loopback=$(psql -h 127.0.0.1 -p 22919 -U postgres -d pgcenter_fixtures -Atqc \
  "SELECT coalesce(bool_and(address IN ('127.0.0.1', '::1')), false) FROM pg_hba_file_rules WHERE type LIKE 'host%'")
if [[ "${standby_listener}" != "127.0.0.1" || "${standby_hba_loopback}" != "t" ]]; then
  echo "PostgreSQL 19 standby listener/HBA is not loopback-only" >&2
  exit 1
fi

# Final availability check
for v in 14 15 16 17 18 19; do
  port="219${v}"
  pg_isready -t 10 -h 127.0.0.1 -p "$port" -U postgres -d pgcenter_fixtures
done
