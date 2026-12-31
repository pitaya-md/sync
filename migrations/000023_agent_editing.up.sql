ALTER TABLE agent_accesses
    ADD COLUMN mode TEXT NOT NULL DEFAULT 'read' CHECK (mode IN ('read', 'edit')),
    ADD COLUMN all_folders BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN changed_at TIMESTAMPTZ;
