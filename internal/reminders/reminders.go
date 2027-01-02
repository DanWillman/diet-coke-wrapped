// Package reminders runs the owner's scheduled reminders and delivers them as
// web push notifications to every device that turned notifications on.
//
// Rules:
//   - A reminder runs at most once per local day, on its chosen weekdays, at
//     or after its time of day in its own time zone.
//   - If the server was down at that moment, a reminder more than Grace late
//     is skipped, not sent late (no burst of stale reminders after a restart).
//   - Conditions are checked when it runs: "none_today" skips if anything is
//     logged today; "below" skips once the day's count reaches the threshold.
//   - A device the push service reports as gone is removed.
package reminders

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/DanWillman/diet-coke-wrapped/internal/push"
	"github.com/DanWillman/diet-coke-wrapped/internal/store"
)

const (
	settingKey     = "vapid_private_key"
	settingSubject = "push_subject"
	Grace          = 30 * time.Minute
	tick           = 30 * time.Second
)

// Notifier sends a message to the owner's devices.
type Notifier struct {
	Store  *store.Store
	Keys   *push.Keys
	Client *http.Client
	Now    func() time.Time
}

// NewNotifier loads the VAPID keys, creating them on first run.
func NewNotifier(ctx context.Context, st *store.Store, now func() time.Time) (*Notifier, error) {
	_, fresh, err := push.NewKeys()
	if err != nil {
		return nil, err
	}
	saved, err := st.SetSettingIfAbsent(ctx, settingKey, fresh)
	if err != nil {
		return nil, err
	}
	keys, err := push.ParseKeys(saved)
	if err != nil {
		return nil, fmt.Errorf("stored push keys: %w", err)
	}
	return &Notifier{Store: st, Keys: keys, Now: now}, nil
}

// RememberOrigin records the app's public origin (from a signed-in request);
// push services require a contact URL in the VAPID token.
func (n *Notifier) RememberOrigin(ctx context.Context, host string) error {
	if host == "" {
		return nil
	}
	return n.Store.SetSetting(ctx, settingSubject, "https://"+host)
}

// Result of one delivery round.
type Result struct {
	Sent    int `json:"sent"`
	Failed  int `json:"failed"`
	Removed int `json:"removed"`
}

// SendAll delivers m to every device, or only to the device with endpoint
// only when it is set.
func (n *Notifier) SendAll(ctx context.Context, m push.Message, only string) (Result, error) {
	var r Result
	subs, err := n.Store.PushSubscriptions(ctx)
	if err != nil {
		return r, err
	}
	subject, ok, err := n.Store.Setting(ctx, settingSubject)
	if err != nil {
		return r, err
	}
	if !ok {
		subject = "mailto:owner@localhost"
	}
	s := &push.Sender{Keys: n.Keys, Subject: subject, Client: n.Client, Now: n.Now}
	for _, sub := range subs {
		if only != "" && sub.Endpoint != only {
			continue
		}
		err := s.Send(ctx, push.Subscription{Endpoint: sub.Endpoint, P256DH: sub.P256DH, Auth: sub.Auth}, m, 4*time.Hour)
		switch {
		case err == nil:
			r.Sent++
			n.Store.RecordPushResult(ctx, sub.ID, "")
		case err == push.Gone:
			r.Removed++
			n.Store.DeletePushSubscription(ctx, sub.Endpoint)
			slog.Info("push subscription removed (gone)", "label", sub.Label)
		default:
			r.Failed++
			n.Store.RecordPushResult(ctx, sub.ID, err.Error())
			slog.Warn("push failed", "label", sub.Label, "err", err)
		}
	}
	return r, nil
}

// Scheduler checks reminders on a timer.
type Scheduler struct {
	Store    *store.Store
	Notifier *Notifier
	Now      func() time.Time
}

func (s *Scheduler) Run(ctx context.Context) {
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		if err := s.Tick(ctx); err != nil && ctx.Err() == nil {
			slog.Error("reminders", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Tick runs every reminder that is due now.
func (s *Scheduler) Tick(ctx context.Context) error {
	rs, err := s.Store.Reminders(ctx)
	if err != nil {
		return err
	}
	for _, r := range rs {
		if !r.Enabled {
			continue
		}
		loc, err := time.LoadLocation(r.Timezone)
		if err != nil {
			continue
		}
		now := s.Now().In(loc)
		today := now.Format(time.DateOnly)
		if r.LastFiredDate != nil && *r.LastFiredDate == today {
			continue
		}
		if r.Days&(1<<int(now.Weekday())) == 0 {
			continue
		}
		due := time.Date(now.Year(), now.Month(), now.Day(), r.Minute/60, r.Minute%60, 0, 0, loc)
		if now.Before(due) {
			continue
		}
		send, why := true, ""
		if now.Sub(due) > Grace {
			send, why = false, "missed (server was not running)"
		} else if r.Condition != store.CondAlways {
			n, err := s.Store.CountOnDate(ctx, today)
			if err != nil {
				return err
			}
			if r.Condition == store.CondNoneToday && n > 0 {
				send, why = false, "already logged today"
			}
			if r.Condition == store.CondBelow && n >= r.Threshold {
				send, why = false, fmt.Sprintf("%d logged today", n)
			}
		}
		if send {
			res, err := s.Notifier.SendAll(ctx, Message(r), "")
			if err != nil {
				return err
			}
			slog.Info("reminder sent", "id", r.ID, "sent", res.Sent, "failed", res.Failed)
		} else {
			slog.Info("reminder skipped", "id", r.ID, "why", why)
		}
		if err := s.Store.MarkReminderFired(ctx, r.ID, today); err != nil {
			return err
		}
	}
	return nil
}

// Message is what a reminder shows. A tap opens the app on the Log screen.
func Message(r store.Reminder) push.Message {
	body := r.Message
	if body == "" {
		body = "Tap to log a Diet Coke."
	}
	return push.Message{Title: r.Name, Body: body, URL: "/", Tag: fmt.Sprintf("reminder-%d", r.ID)}
}

// TestMessage is sent by the "Send a test" button.
func TestMessage() push.Message {
	b := make([]byte, 4)
	rand.Read(b)
	return push.Message{Title: "Notifications are on", Body: "Reminders will show up like this.", URL: "/", Tag: fmt.Sprintf("test-%x", b)}
}
