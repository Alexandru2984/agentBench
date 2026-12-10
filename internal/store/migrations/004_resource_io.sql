BEGIN;
ALTER TABLE resource_samples ADD COLUMN agent_io_read_bytes bigint;
ALTER TABLE resource_samples ADD COLUMN agent_io_write_bytes bigint;
ALTER TABLE resource_samples ADD COLUMN agent_io_read_ops bigint;
ALTER TABLE resource_samples ADD COLUMN agent_io_write_ops bigint;
ALTER TABLE resource_samples ADD COLUMN host_io_read_bytes bigint;
ALTER TABLE resource_samples ADD COLUMN host_io_write_bytes bigint;
CREATE INDEX resource_samples_io_idx ON resource_samples(user_id,host_id,observed_at) INCLUDE (agent_io_write_bytes,host_io_write_bytes);
COMMIT;
