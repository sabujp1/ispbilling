-- PostgreSQL Initialization Script
-- Run this after PostgreSQL container is ready

-- Wait for database to be ready
echo "Waiting for PostgreSQL to be ready..."
sleep 10

-- Create extension (run as superuser)
psql -h postgres -U postgres -c "CREATE EXTENSION IF NOT EXISTS \"uuid-ossp\";" || true
psql -h postgres -U postgres -c "CREATE EXTENSION IF NOT EXISTS \"pgcrypto\";" || true

-- Create user and database
psql -h postgres -U postgres <<-EOSQL
    -- Create user
    DO \$\$
    BEGIN
        IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'isp_user') THEN
            CREATE USER isp_user WITH PASSWORD 'isp_secret_pass';
        END IF;
    END
    \$\$;
    
    -- Create billing database
    SELECT 'CREATE DATABASE isp_billing' WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'isp_billing')\\gexec
    
    -- Grant privileges
    GRANT ALL PRIVILEGES ON DATABASE isp_billing TO isp_user;
EOSQL

-- Run migrations
echo "Running migrations..."
psql -h postgres -U postgres -d isp_billing -f /docker-entrypoint-initdb.d/001_initial_schema.sql

echo "PostgreSQL initialization complete!"