package securitytelemetry

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type sensorState struct {
	health SensorHealth
}

type rollingCounter struct {
	started time.Time
	count   int
}

type permanentIngestError struct{ message string }

func (e *permanentIngestError) Error() string { return e.message }

var ErrUnavailable = errors.New("security telemetry is unavailable")

// Service owns local sensor collectors, privacy-preserving enrichment and the
// dedicated security.db store. It does not expose mutation or ingestion HTTP
// routes; sensors are read from local root-owned files/journal only.
type Service struct {
	cfg       Config
	store     *eventStore
	geo       *geoResolver
	secret    []byte
	initError string

	stateMu sync.RWMutex
	sensors map[string]*sensorState

	ingestMu       sync.Mutex
	ingestCounters map[string]rollingCounter

	queryLimiter  *requestLimiter
	storageFault  string
	localNetworks []*net.IPNet

	lifecycleMu sync.Mutex
	ctx         context.Context
	cancel      context.CancelFunc
	started     bool
	closed      bool
	wg          sync.WaitGroup
}

func New(config *Config) (*Service, error) {
	cfg := config.normalize()
	secret, err := loadOrCreateSecret(cfg.SecretPath)
	if err != nil {
		return nil, err
	}
	store, err := openEventStore(cfg)
	if err != nil {
		return nil, err
	}
	service := newServiceBase(cfg)
	service.secret = secret
	service.store = store
	service.geo = newGeoResolver(cfg.GeoIPMMDBPath, cfg.GeoPrecision)
	return service, nil
}

// NewUnavailable preserves the authenticated read contract if local security
// state cannot be initialized. The error is reduced to a fixed public message;
// paths and database details are not exposed through the API.
func NewUnavailable(config *Config, cause error) *Service {
	cfg := config.normalize()
	service := newServiceBase(cfg)
	service.initError = "Security telemetry storage could not be initialized."
	if cause == nil {
		service.initError = "Security telemetry is unavailable."
	}
	for _, sensor := range service.sensors {
		sensor.health.Status = "unavailable"
		sensor.health.Message = service.initError
	}
	return service
}

func newServiceBase(cfg Config) *Service {
	service := &Service{
		cfg:           cfg,
		localNetworks: localInterfaceNetworks(),
		sensors: map[string]*sensorState{
			SensorSuricata: {health: SensorHealth{ID: SensorSuricata, Status: "unavailable", Message: "Suricata collector has not started."}},
			SensorFail2Ban: {health: SensorHealth{ID: SensorFail2Ban, Status: "unavailable", Message: "Fail2Ban collector has not started."}},
			SensorGeoIP:    {health: SensorHealth{ID: SensorGeoIP, Status: "unavailable", Message: "No local GeoIP database has been loaded."}},
		},
		ingestCounters: make(map[string]rollingCounter),
	}
	service.queryLimiter = newRequestLimiter(cfg.QueryRequestsPerUserMinute)
	return service
}

func loadOrCreateSecret(path string) ([]byte, error) {
	if path == "" {
		return nil, errors.New("security telemetry secret path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create security secret directory: %w", err)
	}
	info, err := os.Lstat(path)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return nil, errors.New("security telemetry secret must be a regular file")
		}
		secret, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, fmt.Errorf("read security telemetry secret: %w", readErr)
		}
		if len(secret) != 32 {
			return nil, errors.New("security telemetry secret has an invalid length")
		}
		if chmodErr := os.Chmod(path, 0o600); chmodErr != nil {
			return nil, fmt.Errorf("secure security telemetry secret: %w", chmodErr)
		}
		return secret, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("inspect security telemetry secret: %w", err)
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return nil, fmt.Errorf("generate security telemetry secret: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create security telemetry secret: %w", err)
	}
	if _, err := file.Write(secret); err != nil {
		file.Close()
		return nil, fmt.Errorf("write security telemetry secret: %w", err)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return nil, fmt.Errorf("sync security telemetry secret: %w", err)
	}
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("close security telemetry secret: %w", err)
	}
	return secret, nil
}

// Start begins bounded background polling. It is safe to call once; Close is
// idempotent and waits for all collector goroutines to stop.
func (s *Service) Start(parent context.Context) error {
	s.lifecycleMu.Lock()
	defer s.lifecycleMu.Unlock()
	if s.closed {
		return errors.New("security telemetry service is closed")
	}
	if s.started {
		return nil
	}
	s.started = true
	if s.store == nil || s.initError != "" {
		return nil
	}
	if parent == nil {
		parent = context.Background()
	}
	s.ctx, s.cancel = context.WithCancel(parent)

	s.run(func() { s.runMaintenance(s.ctx) })
	if !s.cfg.Enabled {
		s.setAllSensors("disabled", "Security telemetry is disabled by local configuration.")
		return nil
	}
	s.run(func() { s.runGeoRefresh(s.ctx) })
	if s.cfg.SuricataEVEPath == "" {
		s.updateSensor(SensorSuricata, "disabled", "Suricata EVE collection is disabled.", nil, false)
	} else {
		s.run(func() {
			s.runFileCollector(s.ctx, SensorSuricata, "suricata-eve", s.cfg.SuricataEVEPath, parseSuricataLine)
		})
	}
	if s.cfg.Fail2BanLogPath != "" && regularLogAvailable(s.cfg.Fail2BanLogPath) {
		s.run(func() {
			s.runFileCollector(s.ctx, SensorFail2Ban, "fail2ban-log", s.cfg.Fail2BanLogPath, parseFail2BanLine)
		})
	} else if s.cfg.Fail2BanJournal {
		s.run(func() { s.runFail2BanJournal(s.ctx) })
	} else {
		s.updateSensor(SensorFail2Ban, "disabled", "Fail2Ban collection is disabled.", nil, false)
	}
	return nil
}

func (s *Service) runMaintenance(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if err := s.store.maintain(now.UTC(), true); err != nil {
				s.stateMu.Lock()
				s.storageFault = "Security telemetry retention maintenance failed."
				s.stateMu.Unlock()
				s.updateSensor(SensorSuricata, "degraded", "Security telemetry retention maintenance failed.", nil, false)
				s.updateSensor(SensorFail2Ban, "degraded", "Security telemetry retention maintenance failed.", nil, false)
			} else {
				s.stateMu.Lock()
				s.storageFault = ""
				s.stateMu.Unlock()
			}
		}
	}
}

func (s *Service) run(function func()) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		function()
	}()
}

func (s *Service) Close() error {
	s.lifecycleMu.Lock()
	if s.closed {
		s.lifecycleMu.Unlock()
		return nil
	}
	s.closed = true
	cancel := s.cancel
	s.lifecycleMu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.wg.Wait()
	var errs []error
	if s.geo != nil {
		if err := s.geo.close(); err != nil {
			errs = append(errs, err)
		}
	}
	if s.store != nil {
		if err := s.store.close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Service) setAllSensors(status, message string) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	for _, sensor := range s.sensors {
		sensor.health.Status = status
		sensor.health.Message = message
	}
}

func (s *Service) updateSensor(id, status, message string, eventAt *time.Time, success bool) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	sensor, exists := s.sensors[id]
	if !exists {
		return
	}
	now := time.Now().UTC()
	sensor.health.Status = status
	sensor.health.Message = sanitizeText(message, 180)
	if eventAt != nil && (sensor.health.LastEventAt == nil || eventAt.After(*sensor.health.LastEventAt)) {
		value := eventAt.UTC()
		sensor.health.LastEventAt = &value
	}
	if success {
		sensor.health.LastSuccessAt = &now
	}
}

func (s *Service) sensorSnapshot(now time.Time) []SensorHealth {
	s.stateMu.RLock()
	defer s.stateMu.RUnlock()
	result := make([]SensorHealth, 0, 3)
	for _, id := range []string{SensorSuricata, SensorFail2Ban, SensorGeoIP} {
		health := s.sensors[id].health
		if s.storageFault != "" && id != SensorGeoIP {
			health.Status = "degraded"
			health.Message = s.storageFault
		}
		if health.Status == "healthy" && health.LastSuccessAt != nil && now.Sub(*health.LastSuccessAt) > 2*time.Minute {
			health.Status = "stale"
			health.Message = "The local collector has not completed a recent successful poll."
		}
		result = append(result, health)
	}
	return result
}

func (s *Service) allowIngest(sensor string, now time.Time) bool {
	s.ingestMu.Lock()
	defer s.ingestMu.Unlock()
	counter := s.ingestCounters[sensor]
	if counter.started.IsZero() || now.Sub(counter.started) >= time.Minute {
		counter = rollingCounter{started: now}
	}
	if counter.count >= s.cfg.MaxIngestPerSensorMinute {
		s.ingestCounters[sensor] = counter
		return false
	}
	counter.count++
	s.ingestCounters[sensor] = counter
	return true
}

func (s *Service) ingest(ctx context.Context, event rawEvent) error {
	now := time.Now().UTC()
	if event.Sensor != SensorSuricata && event.Sensor != SensorFail2Ban {
		return &permanentIngestError{"unsupported security sensor"}
	}
	if !validSeverity(event.Severity) {
		return &permanentIngestError{"unsupported event severity"}
	}
	if event.Action != "observed" && event.Action != "blocked" {
		return &permanentIngestError{"unsupported event action"}
	}
	ip := net.ParseIP(strings.TrimSpace(event.SourceIP))
	if ip == nil {
		return &permanentIngestError{"event source address is invalid"}
	}
	if event.ObservedAt.IsZero() {
		event.ObservedAt = now
	}
	event.ObservedAt = event.ObservedAt.UTC()
	if event.ObservedAt.After(now.Add(5 * time.Minute)) {
		return &permanentIngestError{"event timestamp is too far in the future"}
	}
	if event.ObservedAt.Before(now.Add(-time.Duration(s.cfg.RetentionHours) * time.Hour)) {
		return nil
	}
	if !s.allowIngest(event.Sensor, now) {
		s.updateSensor(event.Sensor, "degraded", "Input rate exceeded the configured safety limit; excess records were dropped.", nil, false)
		return &permanentIngestError{"sensor ingest rate limit exceeded"}
	}

	canonicalIP := ip.String()
	sourceKey := s.pseudonym("source|" + canonicalIP)
	sourceLabel := "src-" + sourceKey[:12]
	geoSource := GeoSource{}
	// A globally routable address assigned to this host (most commonly its
	// public IPv6 prefix) is still a local source. Looking it up in GeoIP made
	// normal outbound policy observations appear as attacks originating at the
	// NAS's own approximate location. Never enrich any source in a directly
	// attached interface network; remote public sources remain eligible.
	if s.geo != nil && geoEnrichmentEligible(ip, s.localNetworks) {
		geoSource, _ = s.geo.lookup(ip)
	}
	geoSource.CountryCode = strings.ToUpper(sanitizeMetadataToken(geoSource.CountryCode, 3))
	if geoSource.CountryCode == "REDACTED" {
		geoSource.CountryCode = ""
	}
	geoSource.Country = sanitizeGeoLabel(geoSource.Country, 80)
	geoSource.Region = sanitizeGeoLabel(geoSource.Region, 80)
	geoSource.City = sanitizeGeoLabel(geoSource.City, 80)
	category := sanitizeText(event.Category, 80)
	if category == "" {
		category = "security-observation"
	}
	evidence := sanitizeText(strings.ReplaceAll(event.Evidence, event.SourceIP, "[address]"), 220)
	if evidence == "" {
		evidence = "Local sensor observation; raw evidence is withheld."
	}
	target := AttackTarget{
		Service:  sanitizeMetadataToken(event.Target.Service, 64),
		Port:     event.Target.Port,
		Protocol: strings.ToUpper(sanitizeMetadataToken(event.Target.Protocol, 12)),
	}
	if target.Port < 1 || target.Port > 65_535 {
		target.Port = 0
	}
	signatureKey := s.pseudonym("signature|" + sanitizeText(event.Signature, 180))
	exactMaterial := strings.Join([]string{
		event.Sensor, event.ObservedAt.Format(time.RFC3339Nano), sourceKey, signatureKey,
		event.Severity, category, event.Action, target.Service, strconv.Itoa(target.Port), target.Protocol,
	}, "|")
	bucketMaterial := strings.Join([]string{
		event.Sensor, event.ObservedAt.Truncate(5 * time.Minute).Format(time.RFC3339), sourceKey, signatureKey,
		event.Severity, category, event.Action, target.Service, strconv.Itoa(target.Port), target.Protocol,
	}, "|")
	eventKey := s.pseudonym("event|" + exactMaterial)
	dedupeKey := s.pseudonym("group|" + bucketMaterial)
	observation := storedObservation{
		Observation: Observation{
			ID: "evt-" + dedupeKey[:20], ObservedAt: event.ObservedAt, Sensor: event.Sensor,
			Severity: event.Severity, Category: category, Action: event.Action, SourceIP: sourceLabel,
			Source: geoSource, Target: target, Count: 1, Evidence: evidence,
		},
		sourceKey: sourceKey, dedupeKey: dedupeKey, eventKey: eventKey,
	}
	if err := s.store.upsert(ctx, observation); err != nil {
		s.updateSensor(event.Sensor, "degraded", "The collector could not store a sanitized observation.", nil, false)
		return err
	}
	s.updateSensor(event.Sensor, "healthy", "Local sensor feed is being collected.", &event.ObservedAt, true)
	return nil
}

func validSeverity(value string) bool {
	switch value {
	case "critical", "high", "medium", "low":
		return true
	default:
		return false
	}
}

func (s *Service) pseudonym(value string) string {
	mac := hmac.New(sha256.New, s.secret)
	_, _ = mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Service) Query(ctx context.Context, query Query) (AttackMapData, error) {
	now := time.Now().UTC()
	data := AttackMapData{
		GeneratedAt: now,
		Window:      query.Window,
		Privacy: Privacy{
			IPMode: "hashed", GeoPrecision: s.cfg.GeoPrecision, RetentionHours: s.cfg.RetentionHours,
		},
		Sensors:      s.sensorSnapshot(now),
		Summary:      Summary{},
		Observations: []Observation{},
	}
	if s.store == nil {
		return data, ErrUnavailable
	}
	summary, stored, err := s.store.query(ctx, query, now)
	if err != nil {
		return AttackMapData{}, err
	}
	data.Summary = summary
	for _, item := range stored {
		data.Observations = append(data.Observations, item.Observation)
	}
	return data, nil
}

func (s *Service) runGeoRefresh(ctx context.Context) {
	refresh := func() {
		available, err := s.geo.refresh()
		if err != nil || !available {
			s.updateSensor(SensorGeoIP, "unavailable", "No readable local GeoIP MMDB database is installed.", nil, false)
			return
		}
		s.updateSensor(SensorGeoIP, "healthy", "Local approximate GeoIP enrichment is available.", nil, true)
	}
	refresh()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			refresh()
		}
	}
}

func windowDuration(window string) (time.Duration, bool) {
	switch window {
	case "1h":
		return time.Hour, true
	case "6h":
		return 6 * time.Hour, true
	case "24h":
		return 24 * time.Hour, true
	case "7d":
		return 7 * 24 * time.Hour, true
	default:
		return 0, false
	}
}

func sortedKeys(values map[string]struct{}) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
