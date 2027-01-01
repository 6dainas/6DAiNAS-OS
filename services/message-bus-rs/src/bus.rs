//! Registered types, and the delivery of events and actions to subscribers.

use std::collections::{BTreeMap, BTreeSet, HashMap};
use std::sync::Mutex;
use std::sync::atomic::{AtomicU64, Ordering};

use serde::Deserialize;
use serde_json::{Value, json};
use tokio::sync::mpsc;
use tokio_tungstenite::tungstenite::Utf8Bytes;

use crate::error;
use crate::platform::lock;

/// How many messages a subscriber can fall behind before newer ones for it
/// are dropped (and counted).
pub const QUEUE_SIZE: usize = 256;
const DROP_LOG_EVERY: u64 = 100;

// ── Types ───────────────────────────────────────────────────────────────────

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct TypeBody {
    #[serde(rename = "sourceID")]
    pub source_id: String,
    pub name: String,
    pub property_type_list: Vec<PropertyBody>,
}

#[derive(Deserialize)]
pub struct PropertyBody {
    pub name: String,
}

#[derive(Clone)]
pub struct RegisteredType {
    source_id: String,
    name: String,
    properties: BTreeSet<String>,
}

/// The registered event types or action types, in the order they came. They
/// live in memory: services register theirs again when the bus restarts, and
/// the Go service's database of them was deleted at every start as well.
#[derive(Default)]
pub struct Types(Mutex<Vec<RegisteredType>>);

impl Types {
    /// Adds a type. Registering it again adds the properties it didn't have.
    pub fn register(&self, source_id: &str, name: &str, properties: impl IntoIterator<Item = String>) {
        let mut types = lock(&self.0);
        match types.iter_mut().find(|t| t.source_id == source_id && t.name == name) {
            Some(known) => known.properties.extend(properties),
            None => types.push(RegisteredType {
                source_id: source_id.into(),
                name: name.into(),
                properties: properties.into_iter().collect(),
            }),
        }
    }

    pub fn all(&self) -> Vec<RegisteredType> {
        lock(&self.0).clone()
    }

    pub fn get(&self, source_id: &str, name: &str) -> Option<RegisteredType> {
        lock(&self.0).iter().find(|t| t.source_id == source_id && t.name == name).cloned()
    }

    pub fn of_source(&self, source_id: &str) -> Vec<RegisteredType> {
        let mut found: Vec<_> = lock(&self.0).iter().filter(|t| t.source_id == source_id).cloned().collect();
        found.sort_by(|a, b| a.name.cmp(&b.name));
        found
    }
}

impl RegisteredType {
    pub fn name(&self) -> &str {
        &self.name
    }

    /// The form in the API description, used when listing all types.
    pub fn api_json(&self) -> Value {
        let properties: Vec<_> = self.properties.iter().map(|p| json!({"name": p})).collect();
        json!({"sourceID": self.source_id, "name": self.name, "propertyTypeList": properties})
    }

    /// The form with capital letters that the routes for one source or one
    /// type have always answered with.
    pub fn model_json(&self) -> Value {
        let properties: Vec<_> = self.properties.iter().map(|p| json!({"Name": p})).collect();
        json!({"SourceID": self.source_id, "Name": self.name, "PropertyTypeList": properties})
    }
}

// ── Messages ────────────────────────────────────────────────────────────────

/// An event or an action.
pub struct Message {
    pub source_id: String,
    pub name: String,
    pub properties: BTreeMap<String, String>,
    pub timestamp: i64,
    /// Events only.
    pub uuid: Option<String>,
}

impl Message {
    /// The form for HTTP and websocket clients.
    pub fn api_json(&self, time: &str) -> String {
        let mut v = json!({
            "sourceID": self.source_id,
            "name": self.name,
            "properties": self.properties,
            "timestamp": time,
        });
        if let Some(uuid) = &self.uuid {
            v["uuid"] = json!(uuid);
        }
        v.to_string()
    }

    /// The form for socket.io clients.
    pub fn socket_io_json(&self) -> Value {
        let mut v = json!({
            "ID": 0,
            "SourceID": self.source_id,
            "Name": self.name,
            "Properties": self.properties,
            "Timestamp": self.timestamp,
        });
        if let Some(uuid) = &self.uuid {
            v["uuid"] = json!(uuid);
        }
        v
    }
}

// ── Subscribers ─────────────────────────────────────────────────────────────

struct Subscriber {
    source_id: String,
    names: Vec<String>,
    queue: mpsc::Sender<Utf8Bytes>,
    dropped: u64,
}

/// Delivers messages to websocket subscribers. Publishing never waits: each
/// subscriber has its own queue and gets its messages in publish order.
pub struct Broker {
    kind: &'static str,
    next_id: AtomicU64,
    /// None once the bus has stopped.
    subscribers: Mutex<Option<HashMap<u64, Subscriber>>>,
}

/// A subscription, which ends when it is dropped.
pub struct Subscription<'a> {
    broker: &'a Broker,
    id: u64,
    pub messages: mpsc::Receiver<Utf8Bytes>,
}

impl Broker {
    pub fn new(kind: &'static str) -> Self {
        Self { kind, next_id: AtomicU64::new(0), subscribers: Mutex::new(Some(HashMap::new())) }
    }

    /// Returns None when the bus is shutting down.
    pub fn subscribe(&self, source_id: &str, names: Vec<String>) -> Option<Subscription<'_>> {
        let (queue, messages) = mpsc::channel(QUEUE_SIZE);
        let id = self.next_id.fetch_add(1, Ordering::Relaxed);
        let subscriber = Subscriber { source_id: source_id.into(), names, queue, dropped: 0 };
        lock(&self.subscribers).as_mut()?.insert(id, subscriber);
        Some(Subscription { broker: self, id, messages })
    }

    /// Queues `text` for every subscriber of the message's source and name.
    pub fn publish(&self, source_id: &str, name: &str, text: &Utf8Bytes) {
        let mut subscribers = lock(&self.subscribers);
        for s in subscribers.iter_mut().flat_map(|s| s.values_mut()) {
            if s.source_id != source_id || !s.names.iter().any(|n| n == name) {
                continue;
            }
            if let Err(mpsc::error::TrySendError::Full(_)) = s.queue.try_send(text.clone()) {
                s.dropped += 1;
                if s.dropped == 1 || s.dropped.is_multiple_of(DROP_LOG_EVERY) {
                    error!(
                        format!("message bus subscriber is not keeping up; dropping {}", self.kind),
                        "source_id": source_id,
                        "dropped_for_subscriber": s.dropped,
                        "queue_size": QUEUE_SIZE
                    );
                }
            }
        }
    }

    /// Ends every subscription and refuses new ones.
    pub fn close(&self) {
        *lock(&self.subscribers) = None;
    }

    #[cfg(test)]
    fn count(&self) -> usize {
        lock(&self.subscribers).as_ref().map_or(0, HashMap::len)
    }
}

impl Drop for Subscription<'_> {
    fn drop(&mut self) {
        if let Some(subscribers) = lock(&self.broker.subscribers).as_mut() {
            subscribers.remove(&self.id);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn delivers_in_order_by_source_and_name() {
        let broker = Broker::new("event");
        let mut a = broker.subscribe("s", vec!["a".into()]).unwrap();
        let mut ab = broker.subscribe("s", vec!["a".into(), "b".into()]).unwrap();
        for (source, name, text) in [("s", "a", "1"), ("s", "b", "2"), ("t", "a", "3"), ("s", "a", "4")] {
            broker.publish(source, name, &text.into());
        }
        let drain = |s: &mut Subscription| {
            std::iter::from_fn(|| s.messages.try_recv().ok().map(|t| t.to_string())).collect::<Vec<_>>()
        };
        assert_eq!(drain(&mut a), ["1", "4"]);
        assert_eq!(drain(&mut ab), ["1", "2", "4"]);
        drop(a);
        assert_eq!(broker.count(), 1);
    }

    #[test]
    fn a_stuck_subscriber_loses_only_its_own_newest() {
        let broker = Broker::new("event");
        let mut stuck = broker.subscribe("s", vec!["a".into()]).unwrap();
        let mut good = broker.subscribe("s", vec!["a".into()]).unwrap();
        for i in 0..QUEUE_SIZE + 10 {
            broker.publish("s", "a", &i.to_string().into());
            assert_eq!(good.messages.try_recv().unwrap(), i.to_string().as_str());
        }
        let got = std::iter::from_fn(|| stuck.messages.try_recv().ok()).count();
        assert_eq!(got, QUEUE_SIZE);
    }

    #[test]
    fn closing_ends_subscriptions() {
        let broker = Broker::new("event");
        let mut s = broker.subscribe("s", vec!["a".into()]).unwrap();
        broker.close();
        assert!(matches!(s.messages.try_recv(), Err(mpsc::error::TryRecvError::Disconnected)));
        assert!(broker.subscribe("s", vec![]).is_none());
    }

    #[test]
    fn registering_again_keeps_properties() {
        let types = Types::default();
        types.register("s", "b", ["y".to_string(), "x".to_string()]);
        types.register("s", "a", []);
        types.register("s", "b", ["z".to_string()]);
        assert_eq!(types.all().iter().map(|t| t.name()).collect::<Vec<_>>(), ["b", "a"]);
        assert_eq!(types.of_source("s").iter().map(|t| t.name()).collect::<Vec<_>>(), ["a", "b"]);
        assert_eq!(
            types.get("s", "b").unwrap().model_json()["PropertyTypeList"],
            json!([{"Name": "x"}, {"Name": "y"}, {"Name": "z"}])
        );
        assert!(types.get("t", "b").is_none());
    }
}
