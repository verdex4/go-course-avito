-- +goose Up
-- Drop the existing foreign key constraint
ALTER TABLE processed_commands
    DROP CONSTRAINT processed_commands_trip_id_fkey;

-- Add a new deferrable constraint
-- DEFERRABLE INITIALLY DEFERRED means the check happens at COMMIT time, not at INSERT time
ALTER TABLE processed_commands
    ADD CONSTRAINT processed_commands_trip_id_fkey
    FOREIGN KEY (trip_id) REFERENCES trips(id) ON DELETE CASCADE
    DEFERRABLE INITIALLY DEFERRED;

-- +goose Down
-- Restore the original immediate constraint
ALTER TABLE processed_commands
    DROP CONSTRAINT processed_commands_trip_id_fkey;

ALTER TABLE processed_commands
    ADD CONSTRAINT processed_commands_trip_id_fkey
    FOREIGN KEY (trip_id) REFERENCES trips(id) ON DELETE CASCADE;
