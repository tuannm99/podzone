#!/bin/sh
# roles.sh [database...]: makes the two logins of our programs on a Postgres server, and these databases. It can run again,
# and does with each new version. See docs/09-pzep/PZEP-0059-logins-of-postgres.md.
#
#   OWNER_USER  makes databases and tables: tenant-manager and the migrations
#   APP_USER    reads and writes rows: podzone and its workers
#
# SERVER is a connection string with {database}. PGUSER and PGPASSWORD are an administrator, or OWNER_USER when somebody
# else makes the logins, such as CloudNativePG. OWNER_PASSWORD and APP_PASSWORD are set each time.
set -eu
export OWNER_USER APP_USER OWNER_PASSWORD="${OWNER_PASSWORD:-}" APP_PASSWORD="${APP_PASSWORD:-}"

export PGOPTIONS='-c client_min_messages=warning'

# Reads SQL. The passwords come from the environment, as everybody on the machine can see arguments.
in_database() {
  psql "$(echo "$SERVER" | sed "s/{database}/$1/")" -qAtX -v ON_ERROR_STOP=1
}

# A cluster can take a second to let a new pod through its network policies.
tries=0
until pg_isready -q -t 2 -d "$(echo "$SERVER" | sed 's/{database}/postgres/')"; do
  tries=$((tries + 1))
  [ "$tries" -lt 30 ] || break # and the first command says what is wrong
  sleep 1
done

if [ "$PGUSER" != "$OWNER_USER" ]; then
  in_database postgres <<'SQL'
\getenv owner OWNER_USER
\getenv owner_password OWNER_PASSWORD
\getenv app APP_USER
\getenv app_password APP_PASSWORD
SELECT format('CREATE ROLE %I', name) FROM unnest(ARRAY[:'owner', :'app']) AS name
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = name)
\gexec
ALTER ROLE :"owner" LOGIN CREATEDB PASSWORD :'owner_password';
ALTER ROLE :"app" LOGIN PASSWORD :'app_password';
-- The owner ends the connections of podzone when it drops or moves a workspace.
GRANT :"app" TO :"owner";
-- An administrator that is no superuser, as in a cloud, gives databases only to a role that it is in.
SELECT format('GRANT %I TO %I', :'owner', current_user)
WHERE NOT (SELECT rolsuper FROM pg_roles WHERE rolname = current_user)
\gexec
SQL
fi

for name in "$@"; do
  export NAME="$name"
  in_database postgres <<'SQL'
\getenv name NAME
\getenv owner OWNER_USER
SELECT format('CREATE DATABASE %I OWNER %I', :'name', :'owner')
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = :'name')
\gexec
SQL
done

# Databases of before the two logins belong to the administrator. All of one changes in one transaction.
for name in $(
  in_database postgres <<'SQL'
\getenv owner OWNER_USER
SELECT datname FROM pg_database
WHERE datdba <> (SELECT oid FROM pg_roles WHERE rolname = :'owner')
  AND (datname IN ('podzone', 'tenant_manager', 'catalog') OR datname ~ '^(tenant|moved)_[0-9a-f]{32}(_[0-9]+)?$')
ORDER BY 1
SQL
); do
  export NAME="$name"
  in_database "$name" <<'SQL'
\getenv name NAME
\getenv owner OWNER_USER
BEGIN;
SET LOCAL default_transaction_read_only = off;
SET TRANSACTION READ WRITE;
CREATE TEMP VIEW ours AS
  SELECT oid, nspname FROM pg_namespace WHERE nspname <> 'information_schema' AND nspname !~ '^pg_';
SELECT format('ALTER SCHEMA %I OWNER TO %I', nspname, :'owner') FROM ours WHERE nspname <> 'public'
UNION ALL
-- The sequence of a column goes with its table.
SELECT format('ALTER TABLE %I.%I OWNER TO %I', nspname, relname, :'owner')
FROM pg_class c JOIN ours ON ours.oid = relnamespace
WHERE relkind IN ('r', 'p', 'v', 'm', 'f', 'S') AND NOT EXISTS (
  SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid
    AND (d.deptype = 'e' OR (relkind = 'S' AND d.deptype IN ('a', 'i') AND d.refclassid = 'pg_class'::regclass)))
UNION ALL
SELECT format('ALTER ROUTINE %s OWNER TO %I', p.oid::regprocedure, :'owner')
FROM pg_proc p JOIN ours ON ours.oid = pronamespace
WHERE NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_proc'::regclass AND d.objid = p.oid AND d.deptype = 'e')
UNION ALL
SELECT format('ALTER TYPE %I.%I OWNER TO %I', nspname, typname, :'owner')
FROM pg_type t JOIN ours ON ours.oid = typnamespace
WHERE typtype IN ('e', 'd', 'r')
  AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_type'::regclass AND d.objid = t.oid AND d.deptype = 'e')
\gexec
ALTER DATABASE :"name" OWNER TO :"owner";
DROP VIEW ours;
COMMIT;
SQL
  echo "$name belongs to $OWNER_USER now"
done

# tenant-manager opens the databases of workspaces, and its own, to APP_USER. These have only podzone and catalog.
for name in "$@"; do
  [ "$name" = podzone ] || [ "$name" = catalog ] || continue
  export NAME="$name"
  in_database "$name" <<'SQL'
\getenv owner OWNER_USER
\getenv app APP_USER
\getenv name NAME
SET ROLE :"owner";
-- CloudNativePG lets nobody else into the database that it makes.
GRANT CONNECT ON DATABASE :"name" TO :"app";
SELECT format('GRANT USAGE ON SCHEMA %1$I TO %2$I;
  GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA %1$I TO %2$I;
  GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA %1$I TO %2$I', nspname, :'app')
FROM pg_namespace WHERE nspname <> 'information_schema' AND nspname !~ '^pg_'
\gexec
-- Also for what migrations will make.
ALTER DEFAULT PRIVILEGES GRANT USAGE ON SCHEMAS TO :"app";
ALTER DEFAULT PRIVILEGES GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO :"app";
ALTER DEFAULT PRIVILEGES GRANT USAGE, SELECT ON SEQUENCES TO :"app";
SQL
done
