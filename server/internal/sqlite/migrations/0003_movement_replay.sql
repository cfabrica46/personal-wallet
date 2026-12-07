-- Opening keys, fingerprints and IDs remain valid after upgrading.
ALTER TABLE idempotent_requests RENAME COLUMN opening_event_id TO event_id;
