-- Роли сервисов auth и notes и их права.
-- Запускается под администратором после миграций (сервис db-roles в docker-compose.yml).
-- Пароли берутся из переменных окружения AUTH_DB_PASSWORD и NOTES_DB_PASSWORD.
-- Скрипт можно запускать повторно: права каждый раз выдаются заново по этому списку.

\set ON_ERROR_STOP on
\getenv auth_password AUTH_DB_PASSWORD
\getenv notes_password NOTES_DB_PASSWORD

BEGIN;

SELECT format('CREATE ROLE %I', r)
FROM unnest(ARRAY['bnn_auth', 'bnn_notes']) AS r
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = r)
\gexec

-- Пул 5 + 2 соединения для ручных проверок.
ALTER ROLE bnn_auth WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE
    NOREPLICATION NOBYPASSRLS NOINHERIT CONNECTION LIMIT 7
    PASSWORD :'auth_password';

-- Пул 10 + LISTEN + 2 соединения для ручных проверок.
ALTER ROLE bnn_notes WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE
    NOREPLICATION NOBYPASSRLS NOINHERIT CONNECTION LIMIT 13
    PASSWORD :'notes_password';

-- Таймауты для всех новых соединений ролей.
ALTER ROLE bnn_auth SET statement_timeout = '2s';
ALTER ROLE bnn_auth SET lock_timeout = '1s';
ALTER ROLE bnn_auth SET idle_in_transaction_session_timeout = '10s';
ALTER ROLE bnn_notes SET statement_timeout = '2s';
ALTER ROLE bnn_notes SET lock_timeout = '1s';
ALTER ROLE bnn_notes SET idle_in_transaction_session_timeout = '10s';

-- База: только подключение.
SELECT format('REVOKE ALL ON DATABASE %I FROM PUBLIC', current_database())
\gexec
SELECT format('GRANT CONNECT ON DATABASE %I TO bnn_auth, bnn_notes', current_database())
\gexec

-- Схема: использовать объекты, но не создавать.
REVOKE ALL ON SCHEMA public FROM PUBLIC;
REVOKE ALL ON SCHEMA public FROM bnn_auth, bnn_notes;
GRANT USAGE ON SCHEMA public TO bnn_auth, bnn_notes;

REVOKE ALL ON ALL TABLES IN SCHEMA public FROM bnn_auth, bnn_notes;

-- auth
GRANT SELECT, INSERT ON users TO bnn_auth;
GRANT UPDATE (password_hash, avatar, totp_secret, is_2fa_enabled, updated_at) ON users TO bnn_auth;
GRANT SELECT, INSERT, DELETE ON refresh_tokens TO bnn_auth;
GRANT UPDATE (revoked_at) ON refresh_tokens TO bnn_auth;
GRANT SELECT, INSERT, DELETE ON api_tokens TO bnn_auth;
GRANT UPDATE (last_used_at) ON api_tokens TO bnn_auth;

-- notes, tags, attachments
GRANT SELECT, INSERT, DELETE ON notes TO bnn_notes;
GRANT UPDATE (title, header, icon, block_ids, updated_at) ON notes TO bnn_notes;
GRANT SELECT, INSERT, DELETE ON blocks TO bnn_notes;
GRANT UPDATE (content, updated_at) ON blocks TO bnn_notes;
GRANT SELECT, INSERT, DELETE ON attachments TO bnn_notes;
GRANT SELECT, INSERT, DELETE ON favorite TO bnn_notes;
GRANT SELECT, INSERT, DELETE ON note_collaborators TO bnn_notes;
GRANT UPDATE (role) ON note_collaborators TO bnn_notes;
GRANT SELECT, INSERT, DELETE ON tags TO bnn_notes;
GRANT UPDATE (name, color, updated_at) ON tags TO bnn_notes;
GRANT SELECT, INSERT, DELETE ON note_tags TO bnn_notes;

COMMIT;
