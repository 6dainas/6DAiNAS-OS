-- 6DAiNAS-OS SQLite Schema
-- Auto-migrated by GORM at startup (services/user-service/pkg/sqlite/db.go)
-- This file is for documentation and manual inspection only.

CREATE TABLE IF NOT EXISTS o_users (
    id                   INTEGER PRIMARY KEY AUTOINCREMENT,
    username             TEXT    NOT NULL UNIQUE,
    password             TEXT    NOT NULL,
    role                 TEXT    NOT NULL DEFAULT 'USER',  -- ADMIN | USER | VIEWER
    email                TEXT    NOT NULL DEFAULT '',
    nickname             TEXT    NOT NULL DEFAULT '',
    avatar               TEXT    NOT NULL DEFAULT '',
    description          TEXT    NOT NULL DEFAULT '',
    onboarding_completed INTEGER NOT NULL DEFAULT 0,       -- bool: 0=false, 1=true
    created_at           DATETIME,
    updated_at           DATETIME
);

CREATE TABLE IF NOT EXISTS onboarding (
    user_id    INTEGER PRIMARY KEY REFERENCES o_users(id) ON DELETE CASCADE,
    name       TEXT NOT NULL DEFAULT '',
    email      TEXT NOT NULL DEFAULT '',
    profession TEXT NOT NULL DEFAULT '',
    experience TEXT NOT NULL DEFAULT '',
    source     TEXT NOT NULL DEFAULT '',
    usage      TEXT NOT NULL DEFAULT '',
    payment    TEXT NOT NULL DEFAULT '',
    feature    TEXT NOT NULL DEFAULT ''
);

-- Role rules:
--   First user created via POST /v1/users/init → role = 'ADMIN'
--   Users created by ADMIN via POST /v1/users  → role = 'ADMIN' | 'USER' | 'VIEWER'

-- Access matrix:
--   ADMIN  → all routes
--   USER   → /files/upload, /system; blocked from /apps, /files/delete, /settings
--   VIEWER → /system (dashboard) only
