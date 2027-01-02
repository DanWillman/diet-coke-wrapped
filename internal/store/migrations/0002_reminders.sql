-- Reminders and web push (M5).

-- Small server settings, e.g. the VAPID key pair for web push.
CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

-- One row per device that turned on notifications.
CREATE TABLE push_subscriptions (
  id          INTEGER PRIMARY KEY,
  endpoint    TEXT NOT NULL UNIQUE,
  p256dh      TEXT NOT NULL,   -- base64url, the device's public key
  auth        TEXT NOT NULL,   -- base64url, the device's auth secret
  label       TEXT NOT NULL DEFAULT '',
  created_at  TEXT NOT NULL,
  last_ok_at  TEXT,
  last_error  TEXT,
  failures    INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE reminders (
  id              INTEGER PRIMARY KEY,
  name            TEXT NOT NULL,              -- notification title
  message         TEXT NOT NULL DEFAULT '',   -- notification body
  minute          INTEGER NOT NULL CHECK (minute BETWEEN 0 AND 1439), -- local time of day
  days            INTEGER NOT NULL CHECK (days BETWEEN 1 AND 127),    -- bit 0 = Sunday … bit 6 = Saturday
  timezone        TEXT NOT NULL,
  condition       TEXT NOT NULL DEFAULT 'always' CHECK (condition IN ('always', 'none_today', 'below')),
  threshold       INTEGER NOT NULL DEFAULT 1 CHECK (threshold BETWEEN 1 AND 50), -- for 'below'
  enabled         INTEGER NOT NULL DEFAULT 1,
  last_fired_date TEXT,                       -- local date it last ran (sent or skipped)
  created_at      TEXT NOT NULL,
  updated_at      TEXT NOT NULL
);
