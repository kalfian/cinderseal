-- Lists and totals must come from an index: sorting many rows needs temporary
-- space, and the totals run for every user in the admin list.
CREATE INDEX seals_created ON seals (created_at, id);
CREATE INDEX seals_owner_active ON seals (owner_id, expires_at) WHERE burned_at IS NULL;
CREATE INDEX seals_owner_burned ON seals (owner_id, burned_at) WHERE burned_at IS NOT NULL;
CREATE INDEX seals_files ON seals (owner_id, size_bytes) WHERE has_blob = 1;

-- From now on a seal keeps its newest 200 events.
DELETE FROM seal_events WHERE id IN (
  SELECT id FROM (SELECT id, row_number() OVER (PARTITION BY seal_id ORDER BY id DESC) AS n FROM seal_events) WHERE n > 200);
