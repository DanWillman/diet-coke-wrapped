-- Initial schema. Volumes are millilitres, money is cents, instants are UTC RFC 3339.

CREATE TABLE vessels (
  id           INTEGER PRIMARY KEY,
  name         TEXT    NOT NULL,
  icon         TEXT    NOT NULL DEFAULT '',
  -- JSON array of {"label": "...", "ml": 355}
  sizes        TEXT    NOT NULL,
  default_size INTEGER NOT NULL DEFAULT 0, -- index into sizes
  sort_order   INTEGER NOT NULL DEFAULT 0,
  archived     INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE varieties (
  id                  INTEGER PRIMARY KEY,
  name                TEXT    NOT NULL,
  color               TEXT    NOT NULL DEFAULT '#c0c0c0',
  caffeine_mg_per_100ml REAL  NOT NULL DEFAULT 0,
  sort_order          INTEGER NOT NULL DEFAULT 0,
  archived            INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE locations (
  id         INTEGER PRIMARY KEY,
  name       TEXT    NOT NULL,
  icon       TEXT    NOT NULL DEFAULT '',
  sort_order INTEGER NOT NULL DEFAULT 0,
  archived   INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE occasions (
  id         INTEGER PRIMARY KEY,
  name       TEXT    NOT NULL,
  icon       TEXT    NOT NULL DEFAULT '',
  sort_order INTEGER NOT NULL DEFAULT 0,
  archived   INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE presets (
  id          INTEGER PRIMARY KEY,
  name        TEXT    NOT NULL,
  vessel_id   INTEGER NOT NULL REFERENCES vessels(id),
  variety_id  INTEGER NOT NULL REFERENCES varieties(id),
  location_id INTEGER NOT NULL REFERENCES locations(id),
  place       TEXT,
  volume_ml   INTEGER NOT NULL,
  cost_cents  INTEGER,
  pinned      INTEGER NOT NULL DEFAULT 0,
  sort_order  INTEGER NOT NULL DEFAULT 0,
  archived    INTEGER NOT NULL DEFAULT 0,
  last_used_at TEXT
);

CREATE TABLE entries (
  id           TEXT    PRIMARY KEY,          -- UUID made on the phone
  consumed_at  TEXT    NOT NULL,             -- UTC instant
  timezone     TEXT    NOT NULL,             -- IANA name from the phone
  local_date   TEXT    NOT NULL,             -- YYYY-MM-DD in timezone, set by server
  local_minute INTEGER,                      -- minute of day, NULL when time unknown
  time_known   INTEGER NOT NULL DEFAULT 1,
  vessel_id    INTEGER NOT NULL REFERENCES vessels(id),
  variety_id   INTEGER NOT NULL REFERENCES varieties(id),
  location_id  INTEGER NOT NULL REFERENCES locations(id),
  preset_id    INTEGER REFERENCES presets(id),
  place        TEXT,
  occasion_id  INTEGER REFERENCES occasions(id),
  rating       INTEGER CHECK (rating BETWEEN 1 AND 5),
  note         TEXT,
  volume_ml    INTEGER NOT NULL,
  caffeine_mg  REAL    NOT NULL,
  cost_cents   INTEGER,                      -- NULL = unknown, not free
  is_refill    INTEGER NOT NULL DEFAULT 0,
  rev          INTEGER NOT NULL DEFAULT 0,   -- phone's edit time in ms; last write wins
  created_at   TEXT    NOT NULL,
  updated_at   TEXT    NOT NULL,
  deleted_at   TEXT
);

CREATE INDEX entries_local_date ON entries(local_date) WHERE deleted_at IS NULL;
CREATE INDEX entries_consumed_at ON entries(consumed_at);

-- Seed data. Caffeine and fountain sizes are starting values to verify against
-- current manufacturer / restaurant figures (see README).
INSERT INTO vessels (id, name, icon, sizes, default_size, sort_order) VALUES
  (1, '12 oz can',        'can',      '[{"label":"12 oz","ml":355}]', 0, 1),
  (2, '7.5 oz mini can',  'minican',  '[{"label":"7.5 oz","ml":222}]', 0, 2),
  (3, '16 oz tall can',   'tallcan',  '[{"label":"16 oz","ml":473}]', 0, 3),
  (4, '16.9 oz bottle',   'bottle',   '[{"label":"16.9 oz","ml":500}]', 0, 4),
  (5, '20 oz bottle',     'bottle',   '[{"label":"20 oz","ml":591}]', 0, 5),
  (6, 'Glass bottle',     'glassbottle', '[{"label":"8 oz","ml":237}]', 0, 6),
  (7, 'Fountain',         'fountain', '[{"label":"Small","ml":473},{"label":"Medium","ml":621},{"label":"Large","ml":887}]', 1, 7),
  (8, 'Glass from a 2 L', 'glass',    '[{"label":"Small glass","ml":237},{"label":"Big glass","ml":473}]', 1, 8);

INSERT INTO varieties (id, name, color, caffeine_mg_per_100ml, sort_order) VALUES
  (1, 'Regular',       '#c8c8cc', 12.96, 1),
  (2, 'Caffeine Free', '#e8d9a0',  0,    2),
  (3, 'Cherry',        '#b3122e', 12.96, 3),
  (4, 'Lime',          '#7fbf3f', 12.96, 4),
  (5, 'Vanilla',       '#e9dcc4', 12.96, 5),
  (6, 'Other',         '#555555', 12.96, 6);

INSERT INTO locations (id, name, icon, sort_order) VALUES
  (1, 'Home',           'home',    1),
  (2, 'Work',           'work',    2),
  (3, 'Restaurant',     'fork',    3),
  (4, 'Fast food',      'fries',   4),
  (5, 'Car',            'car',     5),
  (6, 'Friend''s place','friends', 6),
  (7, 'Movie theater',  'movie',   7),
  (8, 'Travel',         'plane',   8),
  (9, 'Other',          'pin',     9);

INSERT INTO occasions (id, name, icon, sort_order) VALUES
  (1, 'Morning start',   'sunrise', 1),
  (2, 'With a meal',     'meal',    2),
  (3, 'Afternoon slump', 'slump',   3),
  (4, 'Treat',           'star',    4),
  (5, 'Social',          'people',  5),
  (6, 'Road trip',       'road',    6);

INSERT INTO presets (id, name, vessel_id, variety_id, location_id, place, volume_ml, cost_cents, pinned, sort_order) VALUES
  (1, 'Can · Regular · Home', 1, 1, 1, NULL, 355, NULL, 1, 1);
