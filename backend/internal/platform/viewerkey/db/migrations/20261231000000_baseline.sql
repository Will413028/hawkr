CREATE SCHEMA viewerkey;

CREATE TABLE viewerkey.daily_salts (
    salt_day DATE  PRIMARY KEY,
    salt     BYTEA NOT NULL,
    CONSTRAINT daily_salts_salt_check CHECK (octet_length(salt) = 32)
);
