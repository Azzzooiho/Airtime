-- +goose Up
CREATE TABLE settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
-- Every change by the owner, so that it can be undone.
CREATE TABLE settings_history (
  id INTEGER PRIMARY KEY,
  at INTEGER NOT NULL,
  key TEXT NOT NULL,
  old TEXT NOT NULL,
  new TEXT NOT NULL
);

-- +goose Down
DROP TABLE settings_history; DROP TABLE settings;
