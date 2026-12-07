package securitytelemetry

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var (
	fail2BanPattern      = regexp.MustCompile(`\[([^\]]{1,80})\]\s+(?:Restore\s+)?Ban\s+([^\s]+)`)
	ipv4Pattern          = regexp.MustCompile(`(?:\d{1,3}\.){3}\d{1,3}`)
	ipv6CandidatePattern = regexp.MustCompile(`(?i)(?:\[[0-9a-f:.%]+\](?::\d+)?|[0-9a-f]{0,4}:[0-9a-f:.%/]+)`)
)

type eveRecord struct {
	Timestamp string `json:"timestamp"`
	EventType string `json:"event_type"`
	SourceIP  string `json:"src_ip"`
	DestPort  int    `json:"dest_port"`
	Proto     string `json:"proto"`
	AppProto  string `json:"app_proto"`
	Alert     struct {
		Action    string `json:"action"`
		Signature string `json:"signature"`
		Category  string `json:"category"`
		Severity  int    `json:"severity"`
	} `json:"alert"`
	Verdict struct {
		Action string `json:"action"`
	} `json:"verdict"`
}

func parseSuricataLine(line string, now time.Time) (rawEvent, bool, error) {
	var record eveRecord
	if err := json.Unmarshal([]byte(line), &record); err != nil {
		return rawEvent{}, false, fmt.Errorf("invalid EVE JSON: %w", err)
	}
	if record.EventType != "alert" {
		return rawEvent{}, false, nil
	}
	// Suricata's own protocol-decoder diagnostics describe parser quirks in
	// otherwise normal traffic. They are useful in EVE for sensor tuning, but
	// they are not evidence of a remote attack and must not enter the attack
	// telemetry store. Keep this predicate deliberately narrow so ET/custom
	// rules and other genuine alerts remain visible.
	if isInternalSuricataDiagnostic(record.Alert.Category, record.Alert.Signature) {
		return rawEvent{}, false, nil
	}
	if net.ParseIP(strings.TrimSpace(record.SourceIP)) == nil {
		return rawEvent{}, false, errors.New("Suricata alert has an invalid source address")
	}
	observedAt, err := parseEventTime(record.Timestamp, now)
	if err != nil {
		return rawEvent{}, false, err
	}
	category := sanitizeText(record.Alert.Category, 80)
	if category == "" {
		category = "network-alert"
	}
	signature := sanitizeText(record.Alert.Signature, 160)
	if signature == "" {
		signature = "Rule-generated network alert"
	}
	action := "observed"
	if isBlockingAction(record.Alert.Action) || isBlockingAction(record.Verdict.Action) {
		action = "blocked"
	}
	protocol := strings.ToUpper(sanitizeToken(record.Proto, 12))
	service := strings.ToLower(sanitizeToken(record.AppProto, 32))
	if record.DestPort < 1 || record.DestPort > 65_535 {
		record.DestPort = 0
	}
	return rawEvent{
		ObservedAt: observedAt,
		Sensor:     SensorSuricata,
		Severity:   suricataSeverity(record.Alert.Severity, action == "blocked"),
		Category:   category,
		Action:     action,
		SourceIP:   strings.TrimSpace(record.SourceIP),
		Target:     AttackTarget{Service: service, Port: record.DestPort, Protocol: protocol},
		Evidence:   sanitizeText("Suricata alert: "+signature, 220),
		Signature:  signature,
	}, true, nil
}

func parseFail2BanLine(line string, now time.Time) (rawEvent, bool, error) {
	match := fail2BanPattern.FindStringSubmatch(line)
	if len(match) != 3 {
		return rawEvent{}, false, nil
	}
	ip := strings.Trim(strings.TrimSpace(match[2]), "[](),;\"")
	if net.ParseIP(ip) == nil {
		return rawEvent{}, false, errors.New("Fail2Ban event has an invalid source address")
	}
	jail := sanitizeToken(match[1], 64)
	if jail == "" {
		jail = "unknown-jail"
	}
	observedAt := parseFail2BanTime(line, now)
	severity := "medium"
	if strings.Contains(strings.ToLower(jail), "recidive") {
		severity = "high"
	}
	return rawEvent{
		ObservedAt: observedAt,
		Sensor:     SensorFail2Ban,
		Severity:   severity,
		Category:   "authentication-abuse",
		Action:     "blocked",
		SourceIP:   ip,
		Target:     AttackTarget{Service: jail},
		Evidence:   fmt.Sprintf("Fail2Ban jail %s blocked a source after its local policy threshold.", jail),
		Signature:  jail,
	}, true, nil
}

func parseEventTime(value string, now time.Time) (time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return now.UTC(), nil
	}
	formats := []string{
		time.RFC3339Nano,
		"2006-01-02T15:04:05.999999-0700",
		"2006-01-02T15:04:05-0700",
	}
	for _, format := range formats {
		if parsed, err := time.Parse(format, value); err == nil {
			return parsed.UTC(), nil
		}
	}
	return time.Time{}, errors.New("event timestamp is invalid")
}

func parseFail2BanTime(line string, now time.Time) time.Time {
	if len(line) < 19 {
		return now.UTC()
	}
	value := line[:19]
	if parsed, err := time.ParseInLocation("2006-01-02 15:04:05", value, time.Local); err == nil {
		return parsed.UTC()
	}
	return now.UTC()
}

func suricataSeverity(value int, blocked bool) string {
	switch value {
	case 1:
		// EVE priority 1 is the highest rule priority, but an allowed passive
		// observation is not itself proof of critical impact. A confirmed drop
		// or reject is promoted because the sensor enforced the rule.
		if blocked {
			return "critical"
		}
		return "high"
	case 2:
		return "medium"
	default:
		return "low"
	}
}

func isInternalSuricataDiagnostic(category, signature string) bool {
	return strings.EqualFold(strings.TrimSpace(category), "Generic Protocol Command Decode") &&
		strings.HasPrefix(strings.ToUpper(strings.TrimSpace(signature)), "SURICATA ")
}

func isBlockingAction(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "blocked", "block", "drop", "dropped", "reject", "rejected":
		return true
	default:
		return false
	}
}

// sanitizeText removes control characters and address-looking tokens before
// untrusted sensor strings are exposed as evidence. Raw log lines are never
// retained or returned.
func sanitizeText(value string, maxRunes int) string {
	value = ipv4Pattern.ReplaceAllStringFunc(value, func(candidate string) string {
		if net.ParseIP(candidate) != nil {
			return "[address]"
		}
		return candidate
	})
	value = ipv6CandidatePattern.ReplaceAllStringFunc(value, func(candidate string) string {
		if isAddressCandidate(candidate) {
			return "[address]"
		}
		return candidate
	})
	words := strings.FieldsFunc(value, func(r rune) bool { return unicode.IsSpace(r) })
	for index, word := range words {
		candidate := strings.Trim(word, "[](),;\"'<>.")
		if strings.Count(candidate, ":") >= 2 && net.ParseIP(candidate) != nil {
			words[index] = strings.Replace(word, candidate, "[address]", 1)
		}
	}
	value = strings.Join(words, " ")
	runes := []rune(strings.TrimSpace(value))
	if len(runes) > maxRunes {
		runes = runes[:maxRunes]
		value = strings.TrimSpace(string(runes)) + "…"
	} else {
		value = string(runes)
	}
	return value
}

func isAddressCandidate(candidate string) bool {
	candidate = strings.TrimSpace(candidate)
	if strings.HasPrefix(candidate, "[") {
		if closeIndex := strings.Index(candidate, "]"); closeIndex > 1 {
			candidate = candidate[1:closeIndex]
		}
	} else {
		candidate = strings.Trim(candidate, "(),;\"'<>.")
		if slashIndex := strings.LastIndex(candidate, "/"); slashIndex > 0 {
			candidate = candidate[:slashIndex]
		}
	}
	if zoneIndex := strings.LastIndex(candidate, "%"); zoneIndex > 0 {
		candidate = candidate[:zoneIndex]
	}
	return net.ParseIP(candidate) != nil
}

func sanitizeToken(value string, maxRunes int) string {
	var builder strings.Builder
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("._:/+-", r) {
			builder.WriteRune(r)
		}
		if builder.Len() >= maxRunes {
			break
		}
	}
	return builder.String()
}

func sanitizeMetadataToken(value string, maxRunes int) string {
	redacted := sanitizeText(value, maxRunes)
	if strings.Contains(redacted, "[address]") {
		return "redacted"
	}
	return sanitizeToken(redacted, maxRunes)
}

func sanitizeGeoLabel(value string, maxRunes int) string {
	redacted := sanitizeText(value, maxRunes)
	if strings.Contains(redacted, "[address]") {
		return ""
	}
	return redacted
}

func parsePort(value string) int {
	port, _ := strconv.Atoi(value)
	if port < 1 || port > 65_535 {
		return 0
	}
	return port
}
