CREATE SCHEMA "viewerkey";
CREATE TABLE "viewerkey"."daily_salts" (
  "salt_day" date NOT NULL,
  "salt" bytea NOT NULL,
  PRIMARY KEY ("salt_day"),
  CONSTRAINT "daily_salts_salt_check" CHECK (octet_length(salt) = 32)
);
