-- +goose Up

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_migrate') THEN
        CREATE ROLE app_migrate LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_rw') THEN
        CREATE ROLE app_rw LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
    END IF;
END
$$;
-- +goose StatementEnd

-- When migrating as a superuser (a fresh database, before configure-db-roles.sh
-- has run), hand app's objects in public to app_migrate. Not REASSIGN OWNED BY
-- app: with POSTGRES_USER=app, app is the bootstrap superuser and owns system
-- objects, so REASSIGN fails ("required by the database system"). Same object
-- set as helm/configure-db-roles.sql; not yet applied in any shared
-- environment when it was corrected (2026-09-24).
-- +goose StatementBegin
DO $$
DECLARE
    r record;
BEGIN
    IF NOT (EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app')
            AND EXISTS (SELECT 1 FROM pg_roles WHERE rolname = current_user AND rolsuper)) THEN
        RETURN;
    END IF;
    FOR r IN
        SELECT c.relkind, format('%I.%I', n.nspname, c.relname) AS name
        FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'public' AND c.relowner = 'app'::regrole
          AND c.relkind IN ('r', 'p', 'v', 'm', 'f')
          AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_class'::regclass
                            AND d.objid = c.oid AND d.deptype = 'e')
    LOOP
        EXECUTE format(CASE r.relkind
            WHEN 'v' THEN 'ALTER VIEW %s OWNER TO app_migrate'
            WHEN 'm' THEN 'ALTER MATERIALIZED VIEW %s OWNER TO app_migrate'
            WHEN 'f' THEN 'ALTER FOREIGN TABLE %s OWNER TO app_migrate'
            ELSE 'ALTER TABLE %s OWNER TO app_migrate' END, r.name);
    END LOOP;
    FOR r IN
        SELECT format('%I.%I', n.nspname, c.relname) AS name
        FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'public' AND c.relowner = 'app'::regrole AND c.relkind = 'S'
          AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_class'::regclass
                            AND d.objid = c.oid AND d.deptype IN ('a', 'i', 'e'))
    LOOP
        EXECUTE format('ALTER SEQUENCE %s OWNER TO app_migrate', r.name);
    END LOOP;
    FOR r IN
        SELECT t.oid::regtype::text AS name
        FROM pg_type t JOIN pg_namespace n ON n.oid = t.typnamespace
        WHERE n.nspname = 'public' AND t.typowner = 'app'::regrole AND t.typtype IN ('e', 'd', 'r', 'm')
          AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_type'::regclass
                            AND d.objid = t.oid AND d.deptype = 'e')
    LOOP
        EXECUTE format('ALTER TYPE %s OWNER TO app_migrate', r.name);
    END LOOP;
    FOR r IN
        SELECT p.oid::regprocedure::text AS name
        FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
        WHERE n.nspname = 'public' AND p.proowner = 'app'::regrole
          AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_proc'::regclass
                            AND d.objid = p.oid AND d.deptype = 'e')
    LOOP
        EXECUTE format('ALTER ROUTINE %s OWNER TO app_migrate', r.name);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
BEGIN
    EXECUTE format('GRANT CONNECT, TEMPORARY ON DATABASE %I TO app_migrate, app_rw', current_database());
END
$$;
-- +goose StatementEnd
GRANT USAGE, CREATE ON SCHEMA public TO app_migrate;
GRANT USAGE ON SCHEMA public TO app_rw;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO app_rw;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO app_rw;
REVOKE ALL ON TABLE goose_db_version, authkit_schema_migrations FROM app_rw;

ALTER DEFAULT PRIVILEGES FOR ROLE app_migrate IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO app_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrate IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO app_rw;

-- +goose Down
-- Deliberately irreversible: rollback must not recombine serving and DDL rights.
