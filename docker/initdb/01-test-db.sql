-- Separate database for `go test`, so tests never touch the dev data (or Neon).
CREATE DATABASE eneba_test OWNER eneba;
