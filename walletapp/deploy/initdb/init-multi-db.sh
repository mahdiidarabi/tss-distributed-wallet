#!/bin/sh
# Creates one database per node in the single shared Postgres instance
# (MVP per IMPLEMENTATION_PLAN.md §4, §15 item 8).
set -e

for db in node0 node1 node2; do
	psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" <<-EOSQL
		SELECT 'CREATE DATABASE $db'
		WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = '$db')\gexec
	EOSQL
done
