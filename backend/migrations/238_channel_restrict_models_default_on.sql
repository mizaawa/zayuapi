-- New channels restrict requests and model lists to priced models by default.
-- Existing channels keep their current setting (no UPDATE on existing rows).
ALTER TABLE channels ALTER COLUMN restrict_models SET DEFAULT true;
