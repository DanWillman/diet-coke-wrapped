package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// Reminder conditions.
const (
	CondAlways    = "always"     // every time
	CondNoneToday = "none_today" // only if nothing is logged yet today
	CondBelow     = "below"      // only if fewer than Threshold are logged today
)

type Reminder struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	Message       string  `json:"message"`
	Minute        int     `json:"minute"` // local time of day, 0–1439
	Days          int     `json:"days"`   // bit 0 = Sunday … bit 6 = Saturday
	Timezone      string  `json:"timezone"`
	Condition     string  `json:"condition"`
	Threshold     int     `json:"threshold"`
	Enabled       bool    `json:"enabled"`
	LastFiredDate *string `json:"last_fired_date"`
	CreatedAt     string  `json:"created_at"`
	UpdatedAt     string  `json:"updated_at"`
}

func (r *Reminder) validate() error {
	r.Name = strings.TrimSpace(r.Name)
	r.Message = strings.TrimSpace(r.Message)
	switch {
	case r.Name == "" || utf8.RuneCountInString(r.Name) > 60:
		return &ValidationError{"name is required (up to 60 characters)"}
	case utf8.RuneCountInString(r.Message) > 200:
		return &ValidationError{"message can be up to 200 characters"}
	case r.Minute < 0 || r.Minute > 1439:
		return &ValidationError{"time must be between 00:00 and 23:59"}
	case r.Days < 1 || r.Days > 127:
		return &ValidationError{"pick at least one day"}
	case r.Condition != CondAlways && r.Condition != CondNoneToday && r.Condition != CondBelow:
		return &ValidationError{"condition must be always, none_today or below"}
	case r.Threshold < 1 || r.Threshold > 50:
		return &ValidationError{"threshold must be 1–50"}
	}
	if _, err := time.LoadLocation(r.Timezone); err != nil || r.Timezone == "" {
		return &ValidationError{"unknown time zone"}
	}
	return nil
}

const reminderCols = `id, name, message, minute, days, timezone, condition, threshold, enabled, last_fired_date, created_at, updated_at`

func scanReminder(r interface{ Scan(...any) error }) (Reminder, error) {
	var x Reminder
	err := r.Scan(&x.ID, &x.Name, &x.Message, &x.Minute, &x.Days, &x.Timezone, &x.Condition, &x.Threshold, &x.Enabled,
		&x.LastFiredDate, &x.CreatedAt, &x.UpdatedAt)
	return x, err
}

func (s *Store) Reminders(ctx context.Context) ([]Reminder, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+reminderCols+` FROM reminders ORDER BY minute, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Reminder{}
	for rows.Next() {
		r, err := scanReminder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveReminder creates (ID 0) or updates a reminder. Changing the time, days or
// zone clears last_fired_date, so a reminder moved later today still runs today.
func (s *Store) SaveReminder(ctx context.Context, r Reminder) (Reminder, error) {
	if err := r.validate(); err != nil {
		return Reminder{}, err
	}
	now := s.now().UTC().Format(time.RFC3339)
	if r.ID == 0 {
		res, err := s.db.ExecContext(ctx, `INSERT INTO reminders (name, message, minute, days, timezone, condition, threshold, enabled, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, r.Name, r.Message, r.Minute, r.Days, r.Timezone, r.Condition, r.Threshold, r.Enabled, now, now)
		if err != nil {
			return Reminder{}, err
		}
		r.ID, _ = res.LastInsertId()
	} else {
		res, err := s.db.ExecContext(ctx, `UPDATE reminders SET name = ?, message = ?, condition = ?, threshold = ?, enabled = ?, updated_at = ?,
			last_fired_date = CASE WHEN minute = ? AND days = ? AND timezone = ? THEN last_fired_date ELSE NULL END,
			minute = ?, days = ?, timezone = ? WHERE id = ?`,
			r.Name, r.Message, r.Condition, r.Threshold, r.Enabled, now, r.Minute, r.Days, r.Timezone, r.Minute, r.Days, r.Timezone, r.ID)
		if err != nil {
			return Reminder{}, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return Reminder{}, ErrNotFound
		}
	}
	return scanReminder(s.db.QueryRowContext(ctx, `SELECT `+reminderCols+` FROM reminders WHERE id = ?`, r.ID))
}

func (s *Store) DeleteReminder(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM reminders WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkReminderFired records that a reminder ran (or was skipped) for a local date.
func (s *Store) MarkReminderFired(ctx context.Context, id int64, date string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE reminders SET last_fired_date = ? WHERE id = ?`, date, id)
	return err
}

// CountOnDate counts live entries whose local date is date.
func (s *Store) CountOnDate(ctx context.Context, date string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM entries WHERE deleted_at IS NULL AND local_date = ?`, date).Scan(&n)
	return n, err
}

// --- push subscriptions ---

type PushSubscription struct {
	ID        int64   `json:"id"`
	Endpoint  string  `json:"endpoint"`
	P256DH    string  `json:"-"`
	Auth      string  `json:"-"`
	Label     string  `json:"label"`
	CreatedAt string  `json:"created_at"`
	LastOKAt  *string `json:"last_ok_at"`
	LastError *string `json:"last_error"`
	Failures  int     `json:"failures"`
}

// SavePushSubscription adds a device, or refreshes its keys if it is already known.
func (s *Store) SavePushSubscription(ctx context.Context, p PushSubscription) error {
	if !strings.HasPrefix(p.Endpoint, "https://") || len(p.Endpoint) > 2000 || p.P256DH == "" || p.Auth == "" ||
		len(p.P256DH) > 200 || len(p.Auth) > 100 {
		return &ValidationError{"invalid push subscription"}
	}
	if utf8.RuneCountInString(p.Label) > 80 {
		p.Label = string([]rune(p.Label)[:80])
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO push_subscriptions (endpoint, p256dh, auth, label, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (endpoint) DO UPDATE SET p256dh = excluded.p256dh, auth = excluded.auth, label = excluded.label, failures = 0, last_error = NULL`,
		p.Endpoint, p.P256DH, p.Auth, p.Label, s.now().UTC().Format(time.RFC3339))
	return err
}

func (s *Store) PushSubscriptions(ctx context.Context) ([]PushSubscription, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, endpoint, p256dh, auth, label, created_at, last_ok_at, last_error, failures
		FROM push_subscriptions ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PushSubscription{}
	for rows.Next() {
		var p PushSubscription
		if err := rows.Scan(&p.ID, &p.Endpoint, &p.P256DH, &p.Auth, &p.Label, &p.CreatedAt, &p.LastOKAt, &p.LastError, &p.Failures); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) DeletePushSubscription(ctx context.Context, endpoint string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE endpoint = ?`, endpoint)
	return err
}

// RecordPushResult notes a delivery attempt for a device.
func (s *Store) RecordPushResult(ctx context.Context, id int64, errText string) error {
	if errText == "" {
		_, err := s.db.ExecContext(ctx, `UPDATE push_subscriptions SET last_ok_at = ?, last_error = NULL, failures = 0 WHERE id = ?`,
			s.now().UTC().Format(time.RFC3339), id)
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE push_subscriptions SET last_error = ?, failures = failures + 1 WHERE id = ?`, errText, id)
	return err
}

// --- settings ---

func (s *Store) Setting(ctx context.Context, key string) (string, bool, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return v, err == nil, err
}

func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// SetSettingIfAbsent stores value unless key exists, and returns what is stored.
func (s *Store) SetSettingIfAbsent(ctx context.Context, key, value string) (string, error) {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO NOTHING`, key, value); err != nil {
		return "", err
	}
	v, _, err := s.Setting(ctx, key)
	return v, err
}
