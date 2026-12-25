-- +goose Up
CREATE TABLE users (
  id INTEGER PRIMARY KEY,
  username TEXT NOT NULL UNIQUE COLLATE NOCASE,
  password_hash TEXT NOT NULL,
  totp_secret BLOB,                      -- encrypted; NULL until two-step login is started
  totp_enabled INTEGER NOT NULL DEFAULT 0,
  totp_last_step INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);
CREATE TABLE sessions (
  id_hash BLOB PRIMARY KEY,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  csrf_token TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  last_seen_at INTEGER NOT NULL
);
CREATE TABLE recovery_codes (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  code_hash BLOB NOT NULL,
  PRIMARY KEY (user_id, code_hash)
);
CREATE TABLE activity (
  id INTEGER PRIMARY KEY,
  at INTEGER NOT NULL,
  action TEXT NOT NULL,                  -- a translation key, never a sentence
  detail TEXT NOT NULL DEFAULT ''
);
-- One row per kind of recording a phone makes. factor turns time in the file
-- into real time, and stays NULL until the stopwatch check has been done.
CREATE TABLE camera_modes (
  id INTEGER PRIMARY KEY,
  key TEXT NOT NULL UNIQUE,
  fps REAL NOT NULL,
  capture_fps REAL NOT NULL DEFAULT 0,
  factor REAL,
  factor_error REAL NOT NULL DEFAULT 0,
  checked_at INTEGER
);
CREATE TABLE videos (
  id INTEGER PRIMARY KEY AUTOINCREMENT,   -- never reused: browsers keep frame pictures by id
  name TEXT NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('waiting','working','ready','failed')),
  error TEXT NOT NULL DEFAULT '',
  bytes INTEGER NOT NULL DEFAULT 0,
  width INTEGER NOT NULL DEFAULT 0,
  height INTEGER NOT NULL DEFAULT 0,
  duration REAL NOT NULL DEFAULT 0,
  time_base REAL NOT NULL DEFAULT 0,     -- seconds per tick
  ticks TEXT NOT NULL DEFAULT '[]',      -- JSON: time of every frame, in ticks
  camera_mode_id INTEGER REFERENCES camera_modes(id),
  created_at INTEGER NOT NULL
);
CREATE TABLE jumps (
  id INTEGER PRIMARY KEY,
  type TEXT NOT NULL CHECK (type IN ('hips','arms','approach')),
  video_id INTEGER REFERENCES videos(id) ON DELETE SET NULL,
  takeoff_frame INTEGER NOT NULL,
  landing_frame INTEGER NOT NULL,
  flight_seconds REAL NOT NULL,
  height_cm REAL NOT NULL,
  low_cm REAL NOT NULL,
  high_cm REAL NOT NULL,
  bent_knees INTEGER NOT NULL DEFAULT 0,
  jumped_at INTEGER NOT NULL
);
CREATE INDEX jumps_by_type ON jumps(type, jumped_at);
CREATE TABLE reach_tests (
  id INTEGER PRIMARY KEY,
  type TEXT NOT NULL CHECK (type IN ('hips','arms','approach')),
  standing_cm REAL NOT NULL,
  touch_cm REAL NOT NULL,
  tested_at INTEGER NOT NULL
);

-- +goose Down
DROP TABLE reach_tests; DROP TABLE jumps; DROP TABLE videos; DROP TABLE camera_modes;
DROP TABLE activity; DROP TABLE recovery_codes; DROP TABLE sessions; DROP TABLE users;
