DELETE FROM collab_updates u WHERE NOT EXISTS (SELECT 1 FROM vaults v WHERE v.id = u.vault_id);
DELETE FROM collab_documents d WHERE NOT EXISTS (SELECT 1 FROM vaults v WHERE v.id = d.vault_id);

ALTER TABLE collab_documents
    ADD CONSTRAINT collab_documents_vault_id_fkey FOREIGN KEY (vault_id) REFERENCES vaults(id) ON DELETE CASCADE;

ALTER TABLE collab_updates
    ADD CONSTRAINT collab_updates_vault_id_fkey FOREIGN KEY (vault_id) REFERENCES vaults(id) ON DELETE CASCADE;
