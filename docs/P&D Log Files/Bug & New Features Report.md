# 📄 6DAiNAS-OS — Bug & New Features Report

**Date:** 05-05-2026

---

# 🔴 Current System Status

6DAiNAS-OS is currently in a **functional but unstable state**.
Core services are running, but multiple subsystems are **partially failing**, causing UI freezes and inconsistent behavior.

---

# 🚨 Critical Bugs Identified

---

## 🐞 BUG 1 — Onboarding Page Stuck (UI Freeze)

### 🔍 Symptoms:

* User submits onboarding form
* Loading spinner continues indefinitely
* No redirect to dashboard

### ✅ Reality:

* User is actually created successfully (verified in Account page)

### ❌ Root Cause:

* Frontend is waiting for:

  * WebSocket event
  * Storage initialization
* Backend does not send a proper completion response

### 💥 Impact:

* Bad UX
* Users think system is broken
* Onboarding flow unreliable

---

## 🐞 BUG 2 — WebSocket / Message Bus Failure

### 🔍 Logs:

```
websocket.Dial ... bad status
```

### ❌ Root Cause:

* MessageBus event endpoint failing
* Infinite retry loop without backoff

### 💥 Impact:

* UI not updating
* Onboarding completion not detected
* File system events broken

---

## 🐞 BUG 3 — Storage Initialization Failure (rclone)

### 🔍 Logs:

```
rclone is not running (socket not found)
```

### ❌ Root Cause:

* Storage system expects rclone mount
* No active rclone service/socket

### 💥 Impact:

* Files page stuck loading
* Storage shows 0 bytes
* Event system partially broken

---

## 🐞 BUG 4 — Tight Service Coupling (Architecture Issue)

### ❌ Current Flow:

```
Onboarding → Storage → MessageBus → UI
```

### ❌ Problem:

* If ANY service fails → entire flow breaks

### 💥 Impact:

* System not fault-tolerant
* Single failure cascades into full UI freeze

---

# ⚠️ Secondary Issues

* Backend binds to `127.0.0.1` (limits LAN access)
* No health check endpoint
* No dependency validation (Docker / rclone)
* No retry control (infinite loops)

---

# 🛠️ FIX PLAN (Stability First)

---

## ✅ Fix 1 — Onboarding API Redesign

### 🔧 Change:

Backend must return immediate response:

```json
{
  "status": "success",
  "user_created": true,
  "next": "/dashboard"
}
```

### ❌ Remove:

* Waiting for storage
* Waiting for WebSocket events

---

## ✅ Fix 2 — Frontend Logic Update

### 🔧 Change:

* Stop waiting for event bus
* Redirect immediately after API success

---

## ✅ Fix 3 — Storage Decoupling

### 🔧 Change:

* Make storage optional

```go
if storage_error {
   log.Warn("Storage unavailable — continuing")
}
```

---

## ✅ Fix 4 — MessageBus Retry Control

### 🔧 Add:

* Exponential backoff
* Retry limit

Example:

```go
retry_delay *= 2
max_retry = 5
```

---

## ✅ Fix 5 — Health Check API

### 🔧 New Endpoint:

```
GET /v1/sys/health
```

### Response:

```json
{
  "main": "ok",
  "docker": "ok",
  "storage": "warning",
  "messagebus": "warning"
}
```

---

# 🚀 New Feature Plan

---

## 🌐 Feature 1 — Onboarding Analytics API

### 🔧 New Service:

```
6dainas-analytics-service
```

### Purpose:

* Track onboarding users
* Collect usage data
* Enable SaaS insights

---

### API Flow:

```
POST → analytics.6dainas.cloud
```

### Payload Example:

```json
{
  "name": "user",
  "email": "...",
  "profession": ["DevOps"],
  "usage": ["NAS", "AI"],
  "timestamp": "..."
}
```

---

## 🧩 Feature 2 — App Store API

### Domain:

```
apps.6dainas.cloud
```

### Purpose:

* Centralized app repository
* Remote app listing & installation

---

### Example:

```
GET /apps
```

```json
[
  { "name": "Plex", "image": "..." }
]
```

---

## 🤖 Feature 3 — AI Integration

### 🔧 New Service:

```
6dainas-ai-service
```

---

### Features:

#### 1. AI Chat

* Local model / API fallback

#### 2. Smart Suggestions

* App recommendations
* System alerts

#### 3. Auto Troubleshooting

Example:

```
User: Why NAS slow?
AI: High CPU usage from container X
```

---

# 🧱 Proposed Architecture

```
6dainas-main
6dainas-gateway
6dainas-message-bus
6dainas-user-service
6dainas-app-management

+ NEW

6dainas-analytics-service
6dainas-ai-service
apps.6dainas.cloud
```

---

# 📊 Development Roadmap

---

## 🥇 Phase 1 — Stability (Immediate)

* Fix onboarding flow
* Remove blocking dependencies
* Stabilize services

---

## 🥈 Phase 2 — System Reliability

* Health check API
* Logging improvements
* Retry/backoff system

---

## 🥉 Phase 3 — Platform Expansion

* App Store API
* Analytics service

---

## 🏁 Phase 4 — AI Layer

* AI assistant
* Smart automation
* Predictive insights

---

# 💬 Final Assessment

Current state:

* ✅ Functional prototype
* ❌ Not production stable

---

# 🔥 Key Principle Moving Forward

> “System should NEVER freeze — even if components fail”

---

# 🚀 Next Action

Focus ONLY on:

* Stability
* Fault tolerance
* Clean architecture

Then scale features.

---
