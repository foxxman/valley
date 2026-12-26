-- Existing worlds retain their terrain when new generators are introduced.
ALTER TABLE games ADD COLUMN generator_version INTEGER NOT NULL DEFAULT 1
    CHECK (generator_version > 0);
