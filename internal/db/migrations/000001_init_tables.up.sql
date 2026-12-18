CREATE SEQUENCE IF NOT EXISTS users_id_seq
    AS BIGINT;

CREATE TABLE IF NOT EXISTS users (
    id              BIGINT          PRIMARY KEY DEFAULT nextval('users_id_seq'),
    login           VARCHAR(255)    UNIQUE,
    password_hash   VARCHAR(255)
);

ALTER SEQUENCE users_id_seq OWNED BY users.id;
