UPDATE devices SET revoked = true WHERE is_agent = true;

DROP TABLE IF EXISTS agent_accesses;

ALTER TABLE devices DROP COLUMN IF EXISTS is_agent;
