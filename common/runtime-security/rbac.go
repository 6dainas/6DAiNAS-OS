// Package runtimesecurity — Runtime RBAC Engine (v2.0.0 Sprint.27)
//
// Provides a runtime permission graph for service-to-service trust validation,
// API endpoint authorization, and runtime policy enforcement.
//
// Permission model:
//   - Subjects: services ("message-bus"), users (role="admin"), tokens
//   - Resources: endpoints ("/v1/system/runtime/live"), event types ("local-storage:*")
//   - Actions: "read", "write", "subscribe", "publish", "admin"
//
// Usage:
//
//	engine := runtimesecurity.NewEngine()
//	engine.Grant("admin", "*", "admin")
//	engine.Grant("viewer", "/v1/system/*", "read")
//	allowed := engine.Allowed("admin", "/v1/system/deep-health", "read") // true
package runtimesecurity

import (
	"strings"
	"sync"
	"time"

	"github.com/iampmpksamy/6dainas-os/common/utils/logger"
	"go.uber.org/zap"
)

// Action is a permission verb.
type Action string

const (
	ActionRead      Action = "read"
	ActionWrite     Action = "write"
	ActionSubscribe Action = "subscribe"
	ActionPublish   Action = "publish"
	ActionAdmin     Action = "admin"
)

// PolicyRule describes a permission grant.
type PolicyRule struct {
	Subject  string // role or service name; "*" = everyone
	Resource string // path or event type; "*" = all; prefix "local-storage:*" = wildcard
	Action   Action
	Granted  bool // true = allow; false = explicit deny
}

// AuditEntry records an authorization decision.
type AuditEntry struct {
	Subject   string
	Resource  string
	Action    Action
	Allowed   bool
	Reason    string
	Timestamp int64
}

// AuditSink receives audit entries.
type AuditSink func(AuditEntry)

// RBACEngine enforces runtime permission policies.
type RBACEngine struct {
	mu    sync.RWMutex
	rules []PolicyRule

	auditSinks []AuditSink
}

// NewEngine creates an RBACEngine with default deny-all policy.
func NewEngine() *RBACEngine {
	return &RBACEngine{}
}

// Grant adds an allow rule.
func (e *RBACEngine) Grant(subject, resource string, action Action) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.rules = append(e.rules, PolicyRule{Subject: subject, Resource: resource, Action: action, Granted: true})
}

// Deny adds an explicit deny rule (evaluated before grants).
func (e *RBACEngine) Deny(subject, resource string, action Action) {
	e.mu.Lock()
	defer e.mu.Unlock()
	// Denies prepended so they evaluate first.
	e.rules = append([]PolicyRule{{Subject: subject, Resource: resource, Action: action, Granted: false}}, e.rules...)
}

// AddAuditSink registers a function to receive audit log entries.
func (e *RBACEngine) AddAuditSink(fn AuditSink) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.auditSinks = append(e.auditSinks, fn)
}

// Allowed returns true when subject is permitted to perform action on resource.
func (e *RBACEngine) Allowed(subject, resource string, action Action) bool {
	e.mu.RLock()
	rules := e.rules
	e.mu.RUnlock()

	for _, rule := range rules {
		if !matchSubject(rule.Subject, subject) {
			continue
		}
		if !matchResource(rule.Resource, resource) {
			continue
		}
		if rule.Action != action && rule.Action != ActionAdmin {
			continue
		}
		e.audit(AuditEntry{
			Subject:   subject,
			Resource:  resource,
			Action:    action,
			Allowed:   rule.Granted,
			Reason:    "policy match",
			Timestamp: time.Now().UnixMilli(),
		})
		if !rule.Granted {
			logger.Info("rbac: explicit deny",
				zap.String("subject", subject),
				zap.String("resource", resource),
				zap.String("action", string(action)),
			)
		}
		return rule.Granted
	}

	// Default: deny
	e.audit(AuditEntry{
		Subject:   subject,
		Resource:  resource,
		Action:    action,
		Allowed:   false,
		Reason:    "default deny",
		Timestamp: time.Now().UnixMilli(),
	})
	return false
}

func (e *RBACEngine) audit(entry AuditEntry) {
	for _, sink := range e.auditSinks {
		sink(entry)
	}
}

func matchSubject(pattern, subject string) bool {
	return pattern == "*" || pattern == subject
}

func matchResource(pattern, resource string) bool {
	if pattern == "*" {
		return true
	}
	if strings.HasSuffix(pattern, "*") {
		prefix := strings.TrimSuffix(pattern, "*")
		return strings.HasPrefix(resource, prefix)
	}
	return pattern == resource
}

// DefaultPolicy returns a sensible default policy for 6DAiNAS-OS.
// admin role gets full access; viewer gets read-only on system endpoints.
func DefaultPolicy() *RBACEngine {
	e := NewEngine()
	e.Grant("admin", "*", ActionAdmin)
	e.Grant("service", "/v1/system/*", ActionRead)
	e.Grant("service", "/v2/message_bus/*", ActionPublish)
	e.Grant("service", "/v2/message_bus/*", ActionSubscribe)
	e.Grant("viewer", "/v1/system/health", ActionRead)
	e.Grant("viewer", "/v1/system/runtime", ActionRead)
	e.Grant("viewer", "/v1/system/runtime/live", ActionRead)
	e.Deny("viewer", "/v1/system/runtime/live", ActionWrite)
	return e
}
