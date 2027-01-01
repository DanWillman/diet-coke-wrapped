// Package config reads runtime settings from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port            int
	DataDir         string
	DefaultTimezone string
	// TrackingStart is the first local date with data; days before it are never
	// counted as dry spells or in averages.
	TrackingStart string
	// AccessTeamDomain is e.g. "myteam" or "myteam.cloudflareaccess.com".
	// When it and AccessAUD are both set, every request except /healthz must
	// carry a valid Cloudflare Access token.
	AccessTeamDomain string
	AccessAUD        string
	BackupDaily      int
	BackupMonthly    int
}

func (c Config) AccessEnabled() bool { return c.AccessTeamDomain != "" && c.AccessAUD != "" }

// AccessIssuer is the full issuer URL, e.g. https://myteam.cloudflareaccess.com.
func (c Config) AccessIssuer() string {
	d := strings.TrimSuffix(strings.TrimPrefix(c.AccessTeamDomain, "https://"), "/")
	if !strings.Contains(d, ".") {
		d += ".cloudflareaccess.com"
	}
	return "https://" + d
}

func FromEnv() (Config, error) {
	c := Config{
		Port:             8080,
		DataDir:          "/data",
		DefaultTimezone:  "America/Chicago",
		TrackingStart:    "2027-01-01",
		AccessTeamDomain: os.Getenv("DCW_ACCESS_TEAM_DOMAIN"),
		AccessAUD:        os.Getenv("DCW_ACCESS_AUD"),
		BackupDaily:      14,
		BackupMonthly:    12,
	}
	var err error
	if c.Port, err = envInt("DCW_PORT", c.Port); err != nil {
		return c, err
	}
	if c.BackupDaily, err = envInt("DCW_BACKUP_DAILY", c.BackupDaily); err != nil {
		return c, err
	}
	if c.BackupMonthly, err = envInt("DCW_BACKUP_MONTHLY", c.BackupMonthly); err != nil {
		return c, err
	}
	if v := os.Getenv("DCW_DATA_DIR"); v != "" {
		c.DataDir = v
	}
	if v := os.Getenv("DCW_TIMEZONE"); v != "" {
		c.DefaultTimezone = v
	}
	if _, err := time.LoadLocation(c.DefaultTimezone); err != nil {
		return c, fmt.Errorf("DCW_TIMEZONE: %w", err)
	}
	if v := os.Getenv("DCW_TRACKING_START"); v != "" {
		c.TrackingStart = v
	}
	if _, err := time.Parse(time.DateOnly, c.TrackingStart); err != nil {
		return c, fmt.Errorf("DCW_TRACKING_START must be YYYY-MM-DD: %w", err)
	}
	if (c.AccessTeamDomain == "") != (c.AccessAUD == "") {
		return c, fmt.Errorf("set both DCW_ACCESS_TEAM_DOMAIN and DCW_ACCESS_AUD, or neither")
	}
	return c, nil
}

func envInt(name string, def int) (int, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s must be a non-negative integer", name)
	}
	return n, nil
}
