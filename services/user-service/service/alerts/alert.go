// Package alerts sends problems the NAS reports to people who are not
// looking at the web UI, by webhook and by email (#197).
//
// Services publish an alert on the message bus as an event with these
// properties:
//
//	severity  critical, warning or resolved
//	title     one line
//	message   what happened and what to do
//	id        the same value for as long as it is the same problem
//
// A service may publish the same alert on every check: it is sent once per
// channel, and again only when its severity changes or it comes back after
// "resolved".
package alerts

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Severity of an alert.
type Severity string

const (
	Critical Severity = "critical"
	Warning  Severity = "warning"
	Resolved Severity = "resolved"
	// test is the severity of the message behind "Send test".
	test Severity = "test"
)

const (
	maxTitle   = 200
	maxMessage = 2000
	maxID      = 200
)

// Alert is one problem, or the end of one.
type Alert struct {
	// Key identifies the problem across checks and services.
	Key      string
	Severity Severity
	Title    string
	Message  string
	Time     time.Time
}

// FromEvent reads an alert from the properties of a message-bus event.
func FromEvent(name string, properties map[string]string) (Alert, error) {
	a := Alert{
		Severity: Severity(strings.ToLower(oneLine(plain(properties["severity"]), 20))),
		Title:    oneLine(plain(properties["title"]), maxTitle),
		Message:  truncate(strings.TrimSpace(plain(properties["message"])), maxMessage),
		Key:      name + "|" + oneLine(plain(properties["id"]), maxID),
		Time:     time.Now(),
	}
	switch a.Severity {
	case Critical, Warning, Resolved:
	default:
		return Alert{}, fmt.Errorf("unknown severity %q", a.Severity)
	}
	if a.Title == "" {
		return Alert{}, errors.New("the alert has no title")
	}
	return a, nil
}

// FromDiskEvent turns the "disk added" and "disk removed" events of
// storage-service into an alert. USB drives come and go on purpose, and a
// device without a serial number can't be recognised when it comes back, so
// neither makes an alert.
func FromDiskEvent(name string, properties map[string]string) (Alert, bool) {
	serial := oneLine(properties["serial"], maxID)
	if serial == "" || strings.EqualFold(properties["tran"], "usb") {
		return Alert{}, false
	}
	disk := "Disk " + serial
	for _, key := range []string{"local-storage:model", "model"} {
		if model := oneLine(properties[key], 100); model != "" {
			disk = fmt.Sprintf("Disk %s (%s)", model, serial)
			break
		}
	}
	a := Alert{Key: "disk-removed|" + serial, Time: time.Now()}
	switch name {
	case "local-storage:disk:removed":
		a.Severity = Critical
		a.Title = disk + " is no longer connected"
		a.Message = "The NAS can't see this disk any more. If you did not take it out, check its cable and power: the disk may have failed."
	case "local-storage:disk:added":
		a.Severity = Resolved
		a.Title = disk + " is connected again"
	default:
		return Alert{}, false
	}
	return a, true
}

// plain undoes the JSON quoting some services' publish helpers add to
// string values.
func plain(value string) string {
	if strings.HasPrefix(value, `"`) {
		var s string
		if json.Unmarshal([]byte(value), &s) == nil {
			return s
		}
	}
	return value
}

// StoredProperties is the alert as the Alerts page reads it.
func (a Alert) StoredProperties() map[string]string {
	return map[string]string{"severity": string(a.Severity), "title": a.Title, "message": a.Message}
}

func oneLine(s string, max int) string {
	return truncate(strings.Join(strings.Fields(s), " "), max)
}

func truncate(s string, max int) string {
	if r := []rune(s); len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}
