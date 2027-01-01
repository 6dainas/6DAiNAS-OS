//! Notice cards ("ysk"), kept in the same SQLite database as the Go service.
//!
//! The database has its own thread, so a slow disk never holds up events.

use std::io;
use std::path::Path;
use std::sync::mpsc::{Receiver, SyncSender, TrySendError, sync_channel};
use std::time::Duration;

use rusqlite::{Connection, OptionalExtension, params};
use serde::{Deserialize, Deserializer, Serialize};
use tokio::sync::oneshot;

use crate::error;
use crate::platform::unix_now;

const ONBOARDING_CARDS: &str = include_str!("onboarding_cards.json");
const ONBOARDING_KEY: &str = "ysk_onboarding_finished";

/// Only this schema is known. A change must be made in the Go service's
/// migrations too while both exist.
const SCHEMA_VERSION: i64 = 1;

/// Go's JSON decoder takes `null` for the empty value.
fn or_default<'de, D: Deserializer<'de>, T: Default + Deserialize<'de>>(d: D) -> Result<T, D::Error> {
    Ok(Option::deserialize(d)?.unwrap_or_default())
}

#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase", default)]
#[derive(Default)]
pub struct Card {
    #[serde(deserialize_with = "or_default")]
    pub id: String,
    #[serde(deserialize_with = "or_default")]
    pub card_type: String,
    #[serde(deserialize_with = "or_default")]
    pub render_type: String,
    #[serde(deserialize_with = "or_default")]
    pub content: Content,
}

#[derive(Debug, Clone, PartialEq, Serialize, Deserialize, Default)]
#[serde(rename_all = "camelCase", default)]
pub struct Content {
    #[serde(deserialize_with = "or_default")]
    title_icon: String,
    #[serde(deserialize_with = "or_default")]
    title_text: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    body_progress: Option<Progress>,
    #[serde(skip_serializing_if = "Option::is_none")]
    body_icon_with_text: Option<IconWithText>,
    #[serde(deserialize_with = "or_default", skip_serializing_if = "Vec::is_empty")]
    body_list: Vec<ListItem>,
    #[serde(deserialize_with = "or_default", skip_serializing_if = "Vec::is_empty")]
    footer_actions: Vec<FooterAction>,
}

#[derive(Debug, Clone, PartialEq, Serialize, Deserialize, Default)]
#[serde(default)]
struct Progress {
    #[serde(deserialize_with = "or_default")]
    label: String,
    #[serde(deserialize_with = "or_default")]
    progress: i64,
}

#[derive(Debug, Clone, PartialEq, Serialize, Deserialize, Default)]
#[serde(default)]
struct IconWithText {
    #[serde(deserialize_with = "or_default")]
    icon: String,
    #[serde(deserialize_with = "or_default")]
    description: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, Deserialize, Default)]
#[serde(rename_all = "camelCase", default)]
struct ListItem {
    #[serde(deserialize_with = "or_default")]
    icon: String,
    #[serde(deserialize_with = "or_default")]
    description: String,
    #[serde(deserialize_with = "or_default")]
    right_text: String,
}

#[derive(Debug, Clone, PartialEq, Serialize, Deserialize, Default)]
#[serde(rename_all = "camelCase", default)]
struct FooterAction {
    #[serde(deserialize_with = "or_default")]
    side: String,
    #[serde(deserialize_with = "or_default")]
    style: String,
    #[serde(deserialize_with = "or_default")]
    text: String,
    #[serde(deserialize_with = "or_default")]
    message_bus: BusAction,
}

#[derive(Debug, Clone, PartialEq, Serialize, Deserialize, Default)]
#[serde(default)]
struct BusAction {
    #[serde(deserialize_with = "or_default")]
    key: String,
    #[serde(deserialize_with = "or_default")]
    payload: String,
}

type Answer<T> = oneshot::Sender<Result<T, String>>;

enum Job {
    /// A card's JSON, from an event.
    Upsert(String),
    Delete(String, Option<Answer<()>>),
    List(Answer<Vec<Card>>),
}

/// A handle to the card database's thread.
pub struct Cards(SyncSender<Job>);

impl Cards {
    pub fn open(path: &Path) -> io::Result<Self> {
        if let Some(dir) = path.parent() {
            std::fs::create_dir_all(dir)?;
        }
        let db = Database::open(path).map_err(io::Error::other)?;
        let (tx, rx) = sync_channel(256);
        std::thread::Builder::new().name("cards".into()).stack_size(512 * 1024).spawn(move || db.run(rx))?;
        Ok(Self(tx))
    }

    /// Handles the `ysk` events. It never waits.
    pub fn on_event(&self, name: &str, mut property: impl FnMut(&str) -> String) {
        let job = match name {
            "ysk:card:upsert" => Job::Upsert(property("card:body")),
            "ysk:card:delete" => Job::Delete(property("card:id"), None),
            _ => return,
        };
        if let Err(TrySendError::Full(_)) = self.0.try_send(job) {
            error!("the card database is not keeping up; dropping event", "name": name);
        }
    }

    pub async fn list(&self) -> Result<Vec<Card>, String> {
        self.ask(Job::List).await
    }

    pub async fn delete(&self, id: String) -> Result<(), String> {
        self.ask(|answer| Job::Delete(id, Some(answer))).await
    }

    async fn ask<T>(&self, job: impl FnOnce(Answer<T>) -> Job) -> Result<T, String> {
        let (tx, rx) = oneshot::channel();
        self.0.try_send(job(tx)).map_err(|_| "the card database is busy".to_string())?;
        rx.await.map_err(|_| "the card database has stopped".to_string())?
    }
}

struct Database(Connection);

impl Database {
    fn open(path: &Path) -> Result<Self, String> {
        let mut db = Connection::open(path).map_err(|e| e.to_string())?;
        db.busy_timeout(Duration::from_secs(5)).map_err(|e| e.to_string())?;
        migrate(&mut db).map_err(|e| format!("migrate {}: {e}", path.display()))?;
        let db = Self(db);
        db.add_onboarding_cards().map_err(|e| e.to_string())?;
        Ok(db)
    }

    fn run(self, jobs: Receiver<Job>) {
        for job in jobs {
            match job {
                Job::Upsert(body) => match serde_json::from_str::<Card>(&body) {
                    Err(err) => error!("failed to umarshal ysk card", "error": err.to_string()),
                    // Short notices are only shown, never kept.
                    Ok(card) if card.card_type == "short-notice" => {}
                    Ok(card) => {
                        if let Err(err) = self.upsert(&card) {
                            error!("failed to upsert ysk card", "error": err.to_string());
                        }
                    }
                },
                Job::Delete(id, answer) => {
                    let done = self.delete(&id).map_err(|e| e.to_string());
                    if let Err(err) = &done {
                        error!("failed to delete ysk card", "error": err);
                    }
                    if let Some(answer) = answer {
                        let _ = answer.send(done);
                    }
                }
                Job::List(answer) => {
                    let _ = answer.send(self.list().map_err(|e| e.to_string()));
                }
            }
        }
    }

    fn add_onboarding_cards(&self) -> rusqlite::Result<()> {
        let done: Option<Option<String>> = self
            .0
            .query_row("SELECT value FROM settings WHERE key = ?", [ONBOARDING_KEY], |r| r.get(0))
            .optional()?;
        if done.is_some() {
            return Ok(());
        }
        let cards: Vec<Card> = serde_json::from_str(ONBOARDING_CARDS)
            .map_err(|e| rusqlite::Error::ToSqlConversionFailure(e.into()))?;
        for card in &cards {
            self.upsert(card)?;
        }
        self.0.execute("INSERT INTO settings (key, value) VALUES (?, 'true')", [ONBOARDING_KEY])?;
        Ok(())
    }

    fn upsert(&self, card: &Card) -> rusqlite::Result<()> {
        let content = serde_json::to_vec(&card.content)
            .map_err(|e| rusqlite::Error::ToSqlConversionFailure(e.into()))?;
        let now = unix_now();
        self.0.execute(
            "INSERT INTO ysk_cards (id, card_type, render_type, content, updated, created)
             VALUES (?1, ?2, ?3, ?4, ?5, ?5)
             ON CONFLICT (id) DO UPDATE SET card_type = excluded.card_type,
                render_type = excluded.render_type, content = excluded.content, updated = excluded.updated",
            params![card.id, card.card_type, card.render_type, content, now],
        )?;
        Ok(())
    }

    fn delete(&self, id: &str) -> rusqlite::Result<()> {
        self.0.execute("DELETE FROM ysk_cards WHERE id LIKE ?", [format!("{id}%")])?;
        Ok(())
    }

    fn list(&self) -> rusqlite::Result<Vec<Card>> {
        let mut query = self.0.prepare(
            "SELECT id, card_type, render_type, content FROM ysk_cards ORDER BY updated DESC, id DESC",
        )?;
        let rows = query.query_map([], |row| {
            // Rows from before the columns existed hold NULL.
            let text = |i| Ok::<_, rusqlite::Error>(row.get::<_, Option<String>>(i)?.unwrap_or_default());
            let content = row.get_ref(3)?.as_bytes_or_null()?.unwrap_or(b"{}");
            Ok(Card {
                id: text(0)?,
                card_type: text(1)?,
                render_type: text(2)?,
                content: serde_json::from_slice(content).map_err(|e| {
                    rusqlite::Error::FromSqlConversionFailure(3, rusqlite::types::Type::Blob, e.into())
                })?,
            })
        })?;
        rows.collect()
    }
}

/// Brings the database to `SCHEMA_VERSION`, recorded the way the Go services
/// do (#53), so either service can open what the other one made.
fn migrate(db: &mut Connection) -> Result<(), Box<dyn std::error::Error>> {
    db.execute_batch(
        "CREATE TABLE IF NOT EXISTS schema_migrations (
            version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at INTEGER NOT NULL)",
    )?;
    let version: i64 =
        db.query_row("SELECT COALESCE(MAX(version), 0) FROM schema_migrations", [], |r| r.get(0))?;
    if version > SCHEMA_VERSION {
        return Err(format!(
            "the database was created by a newer version of 6DAiNAS OS: it has schema version {version}"
        )
        .into());
    }
    if version == SCHEMA_VERSION {
        return Ok(());
    }

    let tx = db.transaction()?;
    let added = tx.execute(
        "INSERT OR IGNORE INTO schema_migrations (version, name, applied_at) VALUES (1, 'baseline', ?)",
        [unix_now()],
    )?;
    if added == 0 {
        return Ok(()); // another process was first
    }
    tx.execute_batch(
        "CREATE TABLE IF NOT EXISTS `ysk_cards` (`id` text,`card_type` text,`render_type` text,
            `content` blob,`updated` integer,`created` integer,PRIMARY KEY (`id`));
         CREATE TABLE IF NOT EXISTS `settings` (`key` text,`value` text,PRIMARY KEY (`key`));",
    )?;
    // Databases from before versioned migrations may lack newer columns.
    for (table, column, kind) in [
        ("ysk_cards", "card_type", "text"),
        ("ysk_cards", "render_type", "text"),
        ("ysk_cards", "content", "blob"),
        ("ysk_cards", "updated", "integer"),
        ("ysk_cards", "created", "integer"),
        ("settings", "value", "text"),
    ] {
        let exists: bool = tx.query_row(
            "SELECT EXISTS (SELECT 1 FROM pragma_table_info(?) WHERE name = ?)",
            [table, column],
            |r| r.get(0),
        )?;
        if !exists {
            tx.execute_batch(&format!("ALTER TABLE {table} ADD COLUMN {column} {kind}"))?;
        }
    }
    tx.commit()?;
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::platform::tests::temp_dir;

    fn ids(db: &Database) -> Vec<String> {
        db.list().unwrap().into_iter().map(|c| c.id).collect()
    }

    #[test]
    fn onboarding_cards_are_added_once() {
        let path = temp_dir("cards").join("bus.db");
        let db = Database::open(&path).unwrap();
        assert_eq!(
            ids(&db),
            ["long-notice:remote:access", "long-notice:file:management", "long-notice:disk:insert"]
        );
        db.delete("long-notice:").unwrap();
        drop(db);
        assert!(ids(&Database::open(&path).unwrap()).is_empty());
    }

    #[test]
    fn upsert_replaces_and_null_is_empty() {
        let db = Database::open(&temp_dir("cards").join("bus.db")).unwrap();
        db.delete("").unwrap();
        let card = |text: &str| -> Card { serde_json::from_str(text).unwrap() };
        db.upsert(&card(r#"{"id":"task:1","cardType":"task","content":{"titleText":"a","bodyProgress":{"label":"x","progress":5}}}"#)).unwrap();
        db.upsert(&card(r#"{"id":"task:1","cardType":"task","content":{"titleText":"b","bodyList":null,"titleIcon":null},"x":1}"#)).unwrap();
        let cards = db.list().unwrap();
        assert_eq!(cards.len(), 1);
        assert_eq!(
            serde_json::to_string(&cards[0]).unwrap(),
            r#"{"id":"task:1","cardType":"task","renderType":"","content":{"titleIcon":"","titleText":"b"}}"#
        );
    }

    #[test]
    fn a_newer_database_is_refused_and_an_old_one_upgraded() {
        let dir = temp_dir("cards");
        let old = Connection::open(dir.join("old.db")).unwrap();
        old.execute_batch(
            "CREATE TABLE ysk_cards (id text, content blob, PRIMARY KEY (id));
             INSERT INTO ysk_cards VALUES ('keep', '{}')",
        )
        .unwrap();
        drop(old);
        let db = Database::open(&dir.join("old.db")).unwrap();
        assert!(ids(&db).contains(&"keep".to_string()));

        db.0.execute("INSERT INTO schema_migrations VALUES (2, 'new', 0)", []).unwrap();
        drop(db);
        assert!(Database::open(&dir.join("old.db")).err().unwrap().contains("newer version"));
    }
}
