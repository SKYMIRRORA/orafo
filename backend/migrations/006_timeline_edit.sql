ALTER TABLE tracks ADD COLUMN locked boolean NOT NULL DEFAULT false;
ALTER TABLE tracks ADD COLUMN muted boolean NOT NULL DEFAULT false;
