package securitytelemetry

import (
	"path/filepath"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
)

const (
	SensorSuricata = "suricata"
	SensorFail2Ban = "fail2ban"
	SensorGeoIP    = "geoip"
)

// Config controls the local-only attack telemetry producer. It intentionally
// contains no remote endpoint or threat-intelligence URL: enrichment is only
// permitted from an on-disk MaxMind-compatible MMDB database.
type Config struct {
	Enabled                    bool   `ini:"Enabled"`
	SuricataEVEPath            string `ini:"SuricataEVEPath"`
	Fail2BanLogPath            string `ini:"Fail2BanLogPath"`
	Fail2BanJournal            bool   `ini:"Fail2BanJournal"`
	GeoIPMMDBPath              string `ini:"GeoIPMMDBPath"`
	GeoPrecision               string `ini:"GeoPrecision"`
	SecretPath                 string `ini:"SecretPath"`
	DatabasePath               string `ini:"DatabasePath"`
	RetentionHours             int    `ini:"RetentionHours"`
	MaxObservations            int    `ini:"MaxObservations"`
	MaxDatabaseBytes           int64  `ini:"MaxDatabaseBytes"`
	MaxIngestPerSensorMinute   int    `ini:"MaxIngestPerSensorMinute"`
	QueryRequestsPerUserMinute int    `ini:"QueryRequestsPerUserMinute"`
	PollIntervalSeconds        int    `ini:"PollIntervalSeconds"`
	MaxReadBytesPerPoll        int64  `ini:"MaxReadBytesPerPoll"`
	InitialReadBytes           int64  `ini:"InitialReadBytes"`
	MaxLineBytes               int    `ini:"MaxLineBytes"`
}

func DefaultConfig() *Config {
	return &Config{
		Enabled:                    true,
		SuricataEVEPath:            "/var/log/suricata/eve.json",
		Fail2BanLogPath:            "/var/log/fail2ban.log",
		Fail2BanJournal:            true,
		GeoIPMMDBPath:              filepath.Join(platform.DataDir(), "security", "GeoLite2-City.mmdb"),
		GeoPrecision:               "region",
		SecretPath:                 filepath.Join(platform.DataDir(), "security", "telemetry.key"),
		DatabasePath:               filepath.Join(platform.DBDir(), "security.db"),
		RetentionHours:             168,
		MaxObservations:            20_000,
		MaxDatabaseBytes:           64 << 20,
		MaxIngestPerSensorMinute:   6_000,
		QueryRequestsPerUserMinute: 120,
		PollIntervalSeconds:        2,
		MaxReadBytesPerPoll:        2 << 20,
		InitialReadBytes:           4 << 20,
		MaxLineBytes:               256 << 10,
	}
}

func (c *Config) normalize() Config {
	defaults := DefaultConfig()
	if c == nil {
		return *defaults
	}
	n := *c
	if n.SecretPath == "" {
		n.SecretPath = defaults.SecretPath
	}
	if n.DatabasePath == "" {
		n.DatabasePath = defaults.DatabasePath
	}
	if n.GeoPrecision != "city" && n.GeoPrecision != "region" && n.GeoPrecision != "country" {
		n.GeoPrecision = defaults.GeoPrecision
	}
	if n.RetentionHours < 1 || n.RetentionHours > 24*30 {
		n.RetentionHours = defaults.RetentionHours
	}
	if n.MaxObservations < 100 || n.MaxObservations > 100_000 {
		n.MaxObservations = defaults.MaxObservations
	}
	if n.MaxDatabaseBytes < 8<<20 || n.MaxDatabaseBytes > 1<<30 {
		n.MaxDatabaseBytes = defaults.MaxDatabaseBytes
	}
	if n.MaxIngestPerSensorMinute < 60 || n.MaxIngestPerSensorMinute > 100_000 {
		n.MaxIngestPerSensorMinute = defaults.MaxIngestPerSensorMinute
	}
	if n.QueryRequestsPerUserMinute < 1 || n.QueryRequestsPerUserMinute > 10_000 {
		n.QueryRequestsPerUserMinute = defaults.QueryRequestsPerUserMinute
	}
	if n.PollIntervalSeconds < 1 || n.PollIntervalSeconds > 60 {
		n.PollIntervalSeconds = defaults.PollIntervalSeconds
	}
	if n.MaxReadBytesPerPoll < 64<<10 || n.MaxReadBytesPerPoll > 32<<20 {
		n.MaxReadBytesPerPoll = defaults.MaxReadBytesPerPoll
	}
	if n.InitialReadBytes < 0 || n.InitialReadBytes > 64<<20 {
		n.InitialReadBytes = defaults.InitialReadBytes
	}
	if n.MaxLineBytes < 4<<10 || n.MaxLineBytes > 1<<20 {
		n.MaxLineBytes = defaults.MaxLineBytes
	}
	return n
}

type Privacy struct {
	IPMode         string `json:"ip_mode"`
	GeoPrecision   string `json:"geo_precision"`
	RetentionHours int    `json:"retention_hours"`
}

type SensorHealth struct {
	ID            string     `json:"id"`
	Status        string     `json:"status"`
	LastEventAt   *time.Time `json:"last_event_at,omitempty"`
	LastSuccessAt *time.Time `json:"last_success_at,omitempty"`
	Message       string     `json:"message"`
}

type Summary struct {
	TotalEvents      int `json:"total_events"`
	GeolocatedEvents int `json:"geolocated_events"`
	UnlocatedEvents  int `json:"unlocated_events"`
	UniqueSources    int `json:"unique_sources"`
}

type GeoSource struct {
	CountryCode      string   `json:"country_code,omitempty"`
	Country          string   `json:"country,omitempty"`
	Region           string   `json:"region,omitempty"`
	City             string   `json:"city,omitempty"`
	Latitude         *float64 `json:"latitude,omitempty"`
	Longitude        *float64 `json:"longitude,omitempty"`
	AccuracyRadiusKM *float64 `json:"accuracy_radius_km,omitempty"`
}

type AttackTarget struct {
	Service  string `json:"service,omitempty"`
	Port     int    `json:"port,omitempty"`
	Protocol string `json:"protocol,omitempty"`
}

type Observation struct {
	ID         string       `json:"id"`
	ObservedAt time.Time    `json:"observed_at"`
	Sensor     string       `json:"sensor"`
	Severity   string       `json:"severity"`
	Category   string       `json:"category"`
	Action     string       `json:"action"`
	SourceIP   string       `json:"source_ip"`
	Source     GeoSource    `json:"source"`
	Target     AttackTarget `json:"target"`
	Count      int          `json:"count"`
	Evidence   string       `json:"evidence"`
}

type AttackMapData struct {
	GeneratedAt  time.Time      `json:"generated_at"`
	Window       string         `json:"window"`
	Privacy      Privacy        `json:"privacy"`
	Sensors      []SensorHealth `json:"sensors"`
	Summary      Summary        `json:"summary"`
	Observations []Observation  `json:"observations"`
}

type AttackMapEnvelope struct {
	Data AttackMapData `json:"data"`
}

type Query struct {
	Window   string
	Severity string
	Sensor   string
	Limit    int
}

type rawEvent struct {
	ObservedAt time.Time
	Sensor     string
	Severity   string
	Category   string
	Action     string
	SourceIP   string
	Target     AttackTarget
	Evidence   string
	Signature  string
}

type storedObservation struct {
	Observation
	sourceKey string
	dedupeKey string
	eventKey  string
}
