#!/bin/bash
set -e

# Initialize distinct PostgreSQL databases for each node in the cluster
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<-EOSQL
    CREATE DATABASE node1;
    CREATE DATABASE node2;
    CREATE DATABASE node3;
EOSQL
