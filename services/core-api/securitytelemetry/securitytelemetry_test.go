package securitytelemetry

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/labstack/echo/v4"
)

func testConfig(t *testing.T) Config {
	t.Helper()
	root := t.TempDir()
	config := *DefaultConfig()
	config.SecretPath = filepath.Join(root, "telemetry.key")
	config.DatabasePath = filepath.Join(root, "security.db")
	config.GeoIPMMDBPath = filepath.Join(root, "missing.mmdb")
	config.SuricataEVEPath = ""
	config.Fail2BanLogPath = ""
	config.Fail2BanJournal = false
	config.MaxDatabaseBytes = 8 << 20
	return config
}

func newTestService(t *testing.T) *Service {
	t.Helper()
	config := testConfig(t)
	service, err := New(&config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.Close(); err != nil {
			t.Errorf("close telemetry service: %v", err)
		}
	})
	return service
}

func sampleEvent(now time.Time) rawEvent {
	return rawEvent{
		ObservedAt: now, Sensor: SensorSuricata, Severity: "high", Category: "attempted-admin",
		Action: "observed", SourceIP: "8.8.8.8", Target: AttackTarget{Port: 22, Protocol: "TCP"},
		Signature: "test signature", Evidence: "Suricata alert from 8.8.8.8 and [2001:4860:4860::8888]:443",
	}
}

func TestSuricataAndFail2BanParsing(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	line := `{"timestamp":"` + now.Format(time.RFC3339) + `","event_type":"alert","src_ip":"8.8.8.8","dest_port":443,"proto":"TCP","app_proto":"tls","alert":{"action":"blocked","signature":"ET test 8.8.8.8","category":"Attempted Admin","severity":1}}`
	event, accepted, err := parseSuricataLine(line, now)
	if err != nil || !accepted {
		t.Fatalf("parse Suricata: accepted=%v err=%v", accepted, err)
	}
	if event.Severity != "critical" || event.Action != "blocked" || event.Target.Port != 443 {
		t.Fatalf("unexpected Suricata event: %#v", event)
	}
	fail2ban, accepted, err := parseFail2BanLine("2026-08-13 12:10:11 fail2ban.actions [sshd] Ban 1.1.1.1", now)
	if err != nil || !accepted || fail2ban.Action != "blocked" || fail2ban.Target.Service != "sshd" {
		t.Fatalf("unexpected Fail2Ban event: %#v accepted=%v err=%v", fail2ban, accepted, err)
	}
}

func TestSuricataSeverityUsesEVEPriorityAndEnforcement(t *testing.T) {
	tests := []struct {
		priority int
		blocked  bool
		want     string
	}{
		{priority: 1, blocked: true, want: "critical"},
		{priority: 1, blocked: false, want: "high"},
		{priority: 2, blocked: true, want: "medium"},
		{priority: 2, blocked: false, want: "medium"},
		{priority: 3, blocked: false, want: "low"},
		{priority: 0, blocked: false, want: "low"},
	}
	for _, test := range tests {
		if got := suricataSeverity(test.priority, test.blocked); got != test.want {
			t.Errorf("priority=%d blocked=%v: got %q want %q", test.priority, test.blocked, got, test.want)
		}
	}
}

func TestSuricataParserRejectsOnlyInternalDecoderDiagnostics(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	tests := []struct {
		name      string
		category  string
		signature string
		accepted  bool
	}{
		{
			name: "normal UI traffic decoder diagnostic", category: "Generic Protocol Command Decode",
			signature: "SURICATA HTTP Request unrecognized authorization method", accepted: false,
		},
		{
			name: "case-insensitive internal diagnostic", category: "generic protocol command decode",
			signature: "suricata ethertype unknown", accepted: false,
		},
		{
			name: "custom rule in same category remains visible", category: "Generic Protocol Command Decode",
			signature: "CUSTOM inbound protocol exploit", accepted: true,
		},
		{
			name: "ET informational policy observation remains visible", category: "Misc activity",
			signature: "ET INFO DNS Query to Cloudflare Tunneling Domain", accepted: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			line := fmt.Sprintf(`{"timestamp":%q,"event_type":"alert","src_ip":"8.8.8.8","dest_port":443,"proto":"TCP","alert":{"action":"allowed","signature":%q,"category":%q,"severity":3}}`,
				now.Format(time.RFC3339), test.signature, test.category)
			event, accepted, err := parseSuricataLine(line, now)
			if err != nil {
				t.Fatalf("parse alert: %v", err)
			}
			if accepted != test.accepted {
				t.Fatalf("accepted=%v want %v; event=%#v", accepted, test.accepted, event)
			}
			if accepted && event.Severity != "low" {
				t.Fatalf("priority 3 observation was overstated: %#v", event)
			}
		})
	}
}

func TestSanitizeTextRedactsAddressForms(t *testing.T) {
	value := sanitizeText("raw 8.8.8.8 ssh_8.8.8.8_prod x8.8.8.8y [2001:4860:4860::8888]:443 2001:4860:4860::8844/64 fe80::1%eth0 invalid 999.999.999.999", 500)
	for _, secret := range []string{"8.8.8.8", "2001:4860:4860::8888", "2001:4860:4860::8844", "fe80::1"} {
		if strings.Contains(value, secret) {
			t.Fatalf("address %q leaked in %q", secret, value)
		}
	}
	if !strings.Contains(value, "999.999.999.999") {
		t.Fatalf("invalid dotted number was falsely redacted: %q", value)
	}
}

func TestTargetMetadataNeverPersistsOrReturnsAddresses(t *testing.T) {
	service := newTestService(t)
	event := sampleEvent(time.Now().UTC())
	event.SourceIP = "9.9.9.9"
	event.Category = "ssh_8.8.8.8_prod"
	event.Evidence = "embedded x8.8.8.8y source marker"
	event.Target.Service = "ssh_8.8.8.8_prod"
	event.Target.Protocol = "[2001:4860:4860::8888]:443"
	if err := service.ingest(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	data, err := service.Query(context.Background(), Query{Window: "24h", Severity: "all", Sensor: "all", Limit: 10})
	if err != nil || len(data.Observations) != 1 {
		t.Fatalf("query privacy event: observations=%d err=%v", len(data.Observations), err)
	}
	encoded, _ := json.Marshal(data)
	for _, raw := range []string{"8.8.8.8", "2001:4860:4860::8888", "9.9.9.9"} {
		if strings.Contains(string(encoded), raw) {
			t.Fatalf("raw address %q returned by API contract: %s", raw, encoded)
		}
	}
	var categoryValue, evidenceValue, serviceValue, protocolValue string
	if err := service.store.db.QueryRow(`SELECT category, evidence, target_service, target_protocol FROM observations LIMIT 1`).Scan(&categoryValue, &evidenceValue, &serviceValue, &protocolValue); err != nil {
		t.Fatal(err)
	}
	for _, stored := range []string{categoryValue, evidenceValue, serviceValue, protocolValue} {
		if strings.Contains(stored, "8.8.8.8") || strings.Contains(stored, "2001:4860") {
			t.Fatalf("raw address persisted in target metadata: %q", stored)
		}
	}
}

func TestBogonAddressesAreNotGeoLocated(t *testing.T) {
	for _, value := range []string{"10.0.0.1", "100.64.0.1", "192.0.2.10", "198.51.100.2", "203.0.113.7", "2001:db8::1", "127.0.0.1"} {
		if isPublicGeoIP(net.ParseIP(value)) {
			t.Fatalf("expected %s to be rejected", value)
		}
	}
	if !isPublicGeoIP(net.ParseIP("8.8.8.8")) {
		t.Fatal("expected public address to pass eligibility check")
	}
}

func TestGeoEnrichmentExcludesLocalPublicPrefix(t *testing.T) {
	_, localPublicV6, err := net.ParseCIDR("2001:4860:1234:5678::/64")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		address string
		want    bool
	}{
		{address: "2001:4860:1234:5678::6", want: false}, // locally assigned global prefix
		{address: "2001:4860:9999::8", want: true},       // remote global source
		{address: "8.8.8.8", want: true},                 // legitimate remote IPv4 source
		{address: "10.0.0.50", want: false},              // private source
	}
	for _, test := range tests {
		if got := geoEnrichmentEligible(net.ParseIP(test.address), []*net.IPNet{localPublicV6}); got != test.want {
			t.Errorf("address %s: eligible=%v want %v", test.address, got, test.want)
		}
	}
}

func TestEventStoreMigratesInitialBetaObservationSemanticsOnce(t *testing.T) {
	config := testConfig(t)
	service, err := New(&config)
	if err != nil {
		t.Fatal(err)
	}
	insert := func(id, sensor, severity, category, action, evidence string, latitude any) {
		t.Helper()
		_, err := service.store.db.Exec(`INSERT INTO observations(
			id, dedupe_key, observed_at, sensor, severity, category, action,
			source_label, source_key, country_code, country, region, city,
			latitude, longitude, accuracy_radius_km, count, evidence
		) VALUES(?, ?, ?, ?, ?, ?, ?, 'src-test', ?, 'IN', 'India', 'Tamil Nadu', '', ?, 80, 110, 1, ?)`,
			id, "dedupe-"+id, time.Now().UTC().UnixMilli(), sensor, severity, category, action, "source-"+id, latitude, evidence)
		if err != nil {
			t.Fatal(err)
		}
	}
	insert("diagnostic", SensorSuricata, "medium", "Generic Protocol Command Decode", "observed", "Suricata alert: SURICATA HTTP decoder warning", 12.5)
	insert("p1-allowed", SensorSuricata, "critical", "attempted-admin", "observed", "rule observation", 12.5)
	insert("p1-blocked", SensorSuricata, "critical", "attempted-admin", "blocked", "rule blocked", 12.5)
	insert("p2", SensorSuricata, "high", "network-alert", "observed", "rule observation", 12.5)
	insert("p3", SensorSuricata, "medium", "misc-activity", "observed", "rule observation", 12.5)
	insert("fail2ban", SensorFail2Ban, "medium", "authentication-abuse", "blocked", "jail blocked", 12.5)
	if _, err := service.store.db.Exec(`PRAGMA user_version = 0`); err != nil {
		t.Fatal(err)
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}

	service, err = New(&config)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if service != nil {
			_ = service.Close()
		}
	}()
	var diagnosticCount int
	if err := service.store.db.QueryRow(`SELECT COUNT(*) FROM observations WHERE id = 'diagnostic'`).Scan(&diagnosticCount); err != nil || diagnosticCount != 0 {
		t.Fatalf("legacy diagnostic count=%d err=%v", diagnosticCount, err)
	}
	wantSeverity := map[string]string{
		"p1-allowed": "high", "p1-blocked": "critical", "p2": "medium", "p3": "low", "fail2ban": "medium",
	}
	for id, want := range wantSeverity {
		var got string
		var latitude sql.NullFloat64
		if err := service.store.db.QueryRow(`SELECT severity, latitude FROM observations WHERE id = ?`, id).Scan(&got, &latitude); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s severity=%q want %q", id, got, want)
		}
		if id == "fail2ban" && !latitude.Valid {
			t.Error("Fail2Ban GeoIP was unexpectedly cleared")
		}
		if id != "fail2ban" && latitude.Valid {
			t.Errorf("legacy Suricata GeoIP remained for %s", id)
		}
	}
	var version int
	if err := service.store.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != eventStoreSchemaVersion {
		t.Fatalf("schema version=%d err=%v", version, err)
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
	service, err = New(&config)
	if err != nil {
		t.Fatal(err)
	}
	var severity string
	if err := service.store.db.QueryRow(`SELECT severity FROM observations WHERE id = 'p1-allowed'`).Scan(&severity); err != nil || severity != "high" {
		t.Fatalf("migration repeated: severity=%q err=%v", severity, err)
	}
}

func TestStoreDedupeAggregationAndFutureBound(t *testing.T) {
	service := newTestService(t)
	now := time.Now().UTC().Truncate(5 * time.Minute).Add(time.Minute)
	event := sampleEvent(now)
	if err := service.ingest(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if err := service.ingest(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	data, err := service.Query(context.Background(), Query{Window: "24h", Severity: "all", Sensor: "all", Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	if data.Summary.TotalEvents != 1 || len(data.Observations) != 1 || data.Observations[0].Count != 1 {
		t.Fatalf("exact replay was counted twice: %#v", data)
	}
	if !strings.HasPrefix(data.Observations[0].SourceIP, "src-") || strings.Contains(data.Observations[0].Evidence, "8.8.8.8") {
		t.Fatalf("privacy contract violated: %#v", data.Observations[0])
	}
	distinct := sampleEvent(now.Add(time.Second))
	if err := service.ingest(context.Background(), distinct); err != nil {
		t.Fatal(err)
	}
	data, err = service.Query(context.Background(), Query{Window: "24h", Severity: "all", Sensor: "all", Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	if data.Summary.TotalEvents != 2 || len(data.Observations) != 1 || data.Observations[0].Count != 2 {
		t.Fatalf("distinct events were not aggregated server-side: %#v", data)
	}

	future := sampleEvent(time.Now().UTC().Add(6 * time.Minute))
	if err := service.ingest(context.Background(), future); err == nil {
		t.Fatal("expected future ingest rejection")
	}
	_, err = service.store.db.Exec(`INSERT INTO observations(
		id,dedupe_key,observed_at,sensor,severity,category,action,source_label,source_key,count,evidence
	) VALUES('future','future',?,'suricata','high','test','observed','src-safe','safe',1,'safe')`, now.Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	data, err = service.Query(context.Background(), Query{Window: "24h", Severity: "all", Sensor: "all", Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Observations) != 1 || data.Summary.TotalEvents != 2 {
		t.Fatalf("future DB row was not filtered: %#v", data.Observations)
	}
}

func TestMaintenanceExpiresRowsAndReplayLedgerWithoutNewIngest(t *testing.T) {
	service := newTestService(t)
	old := time.Now().UTC().Add(-8 * 24 * time.Hour)
	sentinel := "expired-sensitive-sentinel-6dainas"
	observation := storedObservation{
		Observation: Observation{ID: "old", ObservedAt: old, Sensor: SensorSuricata, Severity: "low", Category: sentinel, Action: "observed", SourceIP: "src-old", Count: 1, Evidence: sentinel},
		sourceKey:   "old-source", dedupeKey: "old-dedupe", eventKey: "old-event",
	}
	if err := service.store.upsert(context.Background(), observation); err != nil {
		t.Fatal(err)
	}
	if err := service.store.maintain(time.Now().UTC(), true); err != nil {
		t.Fatal(err)
	}
	var secureDelete int
	if err := service.store.db.QueryRow(`PRAGMA secure_delete`).Scan(&secureDelete); err != nil || secureDelete != 1 {
		t.Fatalf("SQLite secure_delete is not enabled: value=%d err=%v", secureDelete, err)
	}
	for _, table := range []string{"observations", "ingested_events"} {
		var count int
		if err := service.store.db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("%s retained expired rows without new ingest", table)
		}
	}
	for _, path := range []string{service.store.path, service.store.path + "-wal"} {
		contents, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			t.Fatal(err)
		}
		if bytes.Contains(contents, []byte(sentinel)) {
			t.Fatalf("expired telemetry remains recoverable in %s", filepath.Base(path))
		}
	}
}

func TestFileCollectorPartialRotationAndOverlong(t *testing.T) {
	service := newTestService(t)
	path := filepath.Join(t.TempDir(), "eve.json")
	now := time.Now().UTC().Truncate(time.Second)
	line := `{"timestamp":"` + now.Format(time.RFC3339) + `","event_type":"alert","src_ip":"8.8.4.4","alert":{"signature":"test","category":"test","severity":2}}`
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	service.pollFile(context.Background(), SensorSuricata, "test-eve", path, parseSuricataLine)
	data, _ := service.Query(context.Background(), Query{Window: "24h", Severity: "all", Sensor: "all", Limit: 250})
	if data.Summary.TotalEvents != 0 {
		t.Fatal("partial final line should not be ingested")
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.WriteString("\n")
	_ = file.Close()
	service.pollFile(context.Background(), SensorSuricata, "test-eve", path, parseSuricataLine)
	data, _ = service.Query(context.Background(), Query{Window: "24h", Severity: "all", Sensor: "all", Limit: 250})
	if data.Summary.TotalEvents != 1 {
		t.Fatalf("completed line not ingested: %#v", data.Summary)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	service.pollFile(context.Background(), SensorSuricata, "test-eve", path, parseSuricataLine)
	data, _ = service.Query(context.Background(), Query{Window: "24h", Severity: "all", Sensor: "all", Limit: 250})
	if data.Summary.TotalEvents != 1 {
		t.Fatalf("rotated exact event replay was double-counted: %#v", data.Summary)
	}

	service.cfg.MaxReadBytesPerPoll = 64 << 10
	service.cfg.MaxLineBytes = 4 << 10
	overlong := filepath.Join(t.TempDir(), "overlong.log")
	if err := os.WriteFile(overlong, []byte(strings.Repeat("x", 65<<10)), 0o600); err != nil {
		t.Fatal(err)
	}
	service.pollFile(context.Background(), SensorFail2Ban, "overlong", overlong, parseFail2BanLine)
	checkpoint, exists, err := service.store.checkpoint(context.Background(), "overlong")
	if err != nil || !exists || checkpoint.Offset == 0 {
		t.Fatalf("overlong line did not advance bounded checkpoint: %#v exists=%v err=%v", checkpoint, exists, err)
	}
}

func TestJournalStableTimestampAndReplay(t *testing.T) {
	service := newTestService(t)
	timestamp := time.Now().UTC().Add(-time.Minute).UnixMicro()
	record := journalRecord{Cursor: "s=abc;i=1", RealtimeTimestamp: strconv.FormatInt(timestamp, 10), Message: "fail2ban.actions [sshd] Ban 9.9.9.9"}
	encoded, _ := json.Marshal(record)
	cursor, degraded := service.processJournalOutput(context.Background(), append(encoded, '\n'), "")
	if degraded || cursor != record.Cursor {
		t.Fatalf("journal processing failed: cursor=%q degraded=%v", cursor, degraded)
	}
	_, degraded = service.processJournalOutput(context.Background(), append(encoded, '\n'), "")
	if degraded {
		t.Fatal("journal replay should remain valid")
	}
	data, _ := service.Query(context.Background(), Query{Window: "24h", Severity: "all", Sensor: "all", Limit: 250})
	if data.Summary.TotalEvents != 1 {
		t.Fatalf("journal replay counted twice: %#v", data.Summary)
	}
}

func TestJournalArgumentsReadOldestPageAfterCursor(t *testing.T) {
	initial := strings.Join(fail2BanJournalArgs(""), " ")
	if !strings.Contains(initial, "--lines=500") || strings.Contains(initial, "--after-cursor") {
		t.Fatalf("unexpected initial journal arguments: %s", initial)
	}
	paged := strings.Join(fail2BanJournalArgs("s=abc;i=1"), " ")
	for _, required := range []string{
		"--lines=+500", "--after-cursor=s=abc;i=1",
		"--output-fields=__CURSOR,__REALTIME_TIMESTAMP,MESSAGE",
	} {
		if !strings.Contains(paged, required) {
			t.Fatalf("paged journal arguments missing %q: %s", required, paged)
		}
	}
}

func TestHandlerValidationRateLimitAndUnavailable(t *testing.T) {
	service := newTestService(t)
	e := echo.New()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/v1/security/attack-map?window=bad", nil)
	context := e.NewContext(request, recorder)
	if err := service.AttackMapHandler(context); err != nil || recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d err=%v", recorder.Code, err)
	}
	service.queryLimiter = newRequestLimiter(1)
	for index, expected := range []int{http.StatusOK, http.StatusTooManyRequests} {
		recorder = httptest.NewRecorder()
		request = httptest.NewRequest(http.MethodGet, "/v1/security/attack-map?window=1h&severity=all&sensor=all&limit=1", nil)
		request.Header.Set("user_id", "42")
		context = e.NewContext(request, recorder)
		if err := service.AttackMapHandler(context); err != nil || recorder.Code != expected {
			t.Fatalf("request %d: expected %d got %d err=%v", index, expected, recorder.Code, err)
		}
	}
	unavailable := NewUnavailable(nil, nil)
	recorder = httptest.NewRecorder()
	context = e.NewContext(httptest.NewRequest(http.MethodGet, "/v1/security/attack-map", nil), recorder)
	if err := unavailable.AttackMapHandler(context); err != nil || recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected unavailable 503, got %d err=%v", recorder.Code, err)
	}
}

func TestDefaultConfigNormalizesMissingUpgradeKeys(t *testing.T) {
	config := (&Config{Enabled: true}).normalize()
	defaults := DefaultConfig()
	if config.DatabasePath != defaults.DatabasePath || config.RetentionHours != defaults.RetentionHours || config.GeoPrecision != defaults.GeoPrecision {
		t.Fatalf("missing upgrade keys did not receive defaults: %#v", config)
	}
}

func TestDefaultPathsHonorPlatformEnvironment(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv(platform.EnvDataDir, dataRoot)
	config := DefaultConfig()
	if !strings.HasPrefix(config.DatabasePath, dataRoot+string(os.PathSeparator)) ||
		!strings.HasPrefix(config.SecretPath, dataRoot+string(os.PathSeparator)) ||
		!strings.HasPrefix(config.GeoIPMMDBPath, dataRoot+string(os.PathSeparator)) {
		t.Fatalf("security defaults ignored platform data override: %#v", config)
	}
}

func TestDisabledServiceStillStartsMaintenanceLifecycle(t *testing.T) {
	config := testConfig(t)
	config.Enabled = false
	service, err := New(&config)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if service.cancel == nil || service.ctx == nil {
		t.Fatal("disabled service did not establish retention-maintenance lifecycle")
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestMissingFail2BanLogSelectsJournalFallback(t *testing.T) {
	config := testConfig(t)
	config.Fail2BanLogPath = filepath.Join(t.TempDir(), "missing.log")
	config.Fail2BanJournal = true
	if regularLogAvailable(config.Fail2BanLogPath) {
		t.Fatal("missing log unexpectedly available")
	}
	// The Start selection predicate must therefore choose the configured
	// journal fallback rather than a permanently unavailable file collector.
	useLog := config.Fail2BanLogPath != "" && regularLogAvailable(config.Fail2BanLogPath)
	useJournal := !useLog && config.Fail2BanJournal
	if !useJournal {
		t.Fatal("missing Fail2Ban log did not select journal fallback")
	}
}
