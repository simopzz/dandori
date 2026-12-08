-- +goose Up
-- An Exception is now a Deviation, as GLOSSARY.md names it.
ALTER TABLE exception RENAME TO deviation;
ALTER INDEX exception_pkey RENAME TO deviation_pkey;
ALTER INDEX exception_standing RENAME TO deviation_standing;

-- +goose Down
ALTER INDEX deviation_standing RENAME TO exception_standing;
ALTER INDEX deviation_pkey RENAME TO exception_pkey;
ALTER TABLE deviation RENAME TO exception;
