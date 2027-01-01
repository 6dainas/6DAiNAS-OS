//! Logging in the Go service's format, to stdout and to a rotated file.
//!
//! Lines are written by their own thread, so a slow disk never holds up the
//! delivery of events.

use std::fs::{self, File, OpenOptions};
use std::io::{self, Write};
use std::os::unix::fs::OpenOptionsExt;
use std::path::{Path, PathBuf};
use std::sync::{Condvar, Mutex, OnceLock};
use std::time::{Duration, SystemTime};

use crate::platform::{local_time, lock};

/// The limits of `platform.LogFile` in the Go services (#63).
const MAX_SIZE: u64 = 10 * 1024 * 1024;
const MAX_BACKUPS: usize = 60;
const MAX_AGE: Duration = Duration::from_secs(14 * 24 * 3600);

/// Once this much waits for the disk, whoever logs next waits too.
const MAX_WAITING: usize = 512 * 1024;

/// Text on its way to the log thread. Lines are appended to buffers that are
/// reused, rather than sent one by one: freeing each in another thread than
/// it came from made the memory use grow under load.
#[derive(Default)]
struct Waiting {
    /// Service log and access log.
    stdout: String,
    /// Service log only.
    file: String,
    writing: bool,
}

static STARTED: OnceLock<()> = OnceLock::new();
static WAITING: Mutex<Waiting> =
    Mutex::new(Waiting { stdout: String::new(), file: String::new(), writing: false });
/// Signals both new text and that text was written.
static CHANGED: Condvar = Condvar::new();

pub fn init(dir: &Path, name: &str, ext: &str) {
    let mut file = RotatingFile::new(dir, name, ext, MAX_SIZE);
    let run = move || {
        let (mut for_stdout, mut for_file) = (String::new(), String::new());
        loop {
            {
                let mut waiting = lock(&WAITING);
                waiting.writing = false;
                CHANGED.notify_all();
                while waiting.stdout.is_empty() {
                    waiting = CHANGED.wait(waiting).unwrap_or_else(|e| e.into_inner());
                }
                waiting.writing = true;
                std::mem::swap(&mut waiting.stdout, &mut for_stdout);
                std::mem::swap(&mut waiting.file, &mut for_file);
            }
            let _ = io::stdout().write_all(for_stdout.as_bytes());
            if !for_file.is_empty() {
                let _ = file.write(for_file.as_bytes());
            }
            for buffer in [&mut for_stdout, &mut for_file] {
                buffer.clear();
                buffer.shrink_to(16 * 1024);
            }
        }
    };
    if std::thread::Builder::new().name("log".into()).stack_size(128 * 1024).spawn(run).is_ok() {
        let _ = STARTED.set(());
    }
}

/// Waits until everything logged so far is written.
pub fn flush() {
    let busy = |w: &mut Waiting| w.writing || !w.stdout.is_empty();
    if STARTED.get().is_some() {
        let _ = CHANGED.wait_timeout_while(lock(&WAITING), Duration::from_secs(2), busy);
    }
}

fn append(line: &str, to_file: bool) {
    let mut waiting = lock(&WAITING);
    while waiting.stdout.len() > MAX_WAITING {
        waiting = CHANGED.wait(waiting).unwrap_or_else(|e| e.into_inner());
    }
    waiting.stdout.push_str(line);
    if to_file {
        waiting.file.push_str(line);
    }
    // A thread that is writing looks again when it is done.
    if !waiting.writing {
        CHANGED.notify_all();
    }
}

pub fn write(level: &str, message: &str, fields: serde_json::Value) {
    let now = local_time(SystemTime::now());
    let text = format!("{}\t{level}\t{message}\t{fields}\n", now.iso8601_millis());
    match STARTED.get() {
        Some(()) => append(&text, true),
        None => eprint!("{text}"),
    }
}

pub fn access(mut text: String) {
    text.push('\n');
    if STARTED.get().is_some() {
        append(&text, false);
    }
}

#[macro_export]
macro_rules! info {
    ($message:expr $(, $key:literal: $value:expr)* $(,)?) => {
        $crate::logger::write("info", $message.as_ref(), serde_json::json!({$($key: $value),*}))
    };
}

#[macro_export]
macro_rules! error {
    ($message:expr $(, $key:literal: $value:expr)* $(,)?) => {
        $crate::logger::write("error", $message.as_ref(), serde_json::json!({$($key: $value),*}))
    };
}

/// A log file that is renamed and compressed when it is full.
struct RotatingFile {
    dir: PathBuf,
    name: String,
    ext: String,
    max_size: u64,
    open: Option<(File, u64)>,
}

impl RotatingFile {
    fn new(dir: &Path, name: &str, ext: &str, max_size: u64) -> Self {
        Self { dir: dir.into(), name: name.into(), ext: ext.into(), max_size, open: None }
    }

    fn write(&mut self, data: &[u8]) -> io::Result<()> {
        let path = self.dir.join(format!("{}.{}", self.name, self.ext));
        if self.open.is_none() {
            fs::create_dir_all(&self.dir)?;
            let file = OpenOptions::new().append(true).create(true).mode(0o600).open(&path)?;
            let size = file.metadata()?.len();
            self.open = Some((file, size));
        }
        if let Some((_, size)) = self.open
            && size > 0
            && size + data.len() as u64 > self.max_size
        {
            self.open = None;
            self.rotate(&path)?;
            return self.write(data);
        }
        if let Some((file, size)) = &mut self.open {
            if let Err(err) = file.write_all(data) {
                self.open = None;
                return Err(err);
            }
            *size += data.len() as u64;
        }
        Ok(())
    }

    /// Moves the full file to `<name>-<time>.<ext>.gz`, the name the Go
    /// services use, and deletes old ones.
    fn rotate(&self, path: &Path) -> io::Result<()> {
        let stamp = local_time(SystemTime::now()).file_stamp();
        let old = self.dir.join(format!("{}-{stamp}.{}", self.name, self.ext));
        fs::rename(path, &old)?;
        let _ = compress(&old);

        let prefix = format!("{}-", self.name);
        let suffixes = [format!(".{}", self.ext), format!(".{}.gz", self.ext)];
        let mut backups: Vec<PathBuf> = fs::read_dir(&self.dir)?
            .flatten()
            .filter(|e| {
                let name = e.file_name();
                let name = name.to_string_lossy();
                is_stamp(&name, &prefix, &suffixes)
            })
            .map(|e| e.path())
            .collect();
        backups.sort();
        backups.reverse();
        for (i, backup) in backups.iter().enumerate() {
            let expired = fs::metadata(backup)
                .and_then(|m| m.modified())
                .is_ok_and(|t| t.elapsed().is_ok_and(|age| age > MAX_AGE));
            if i >= MAX_BACKUPS || expired {
                let _ = fs::remove_file(backup);
            }
        }
        Ok(())
    }
}

/// Whether `name` is exactly `<prefix><time stamp><suffix>`, so that no
/// other file in the log folder is ever deleted.
fn is_stamp(name: &str, prefix: &str, suffixes: &[String]) -> bool {
    let Some(rest) = name.strip_prefix(prefix) else { return false };
    suffixes.iter().any(|s| {
        rest.strip_suffix(s.as_str()).is_some_and(|stamp| {
            stamp.len() == "2006-01-02T15-04-05.000".len()
                && stamp.bytes().all(|b| b.is_ascii_digit() || b"-T.".contains(&b))
        })
    })
}

fn compress(path: &Path) -> io::Result<()> {
    let mut gz_path = path.as_os_str().to_owned();
    gz_path.push(".gz");
    let out = OpenOptions::new().write(true).create(true).truncate(true).mode(0o600).open(&gz_path)?;
    let mut gz = flate2::write::GzEncoder::new(out, flate2::Compression::default());
    let done = File::open(path).and_then(|mut f| io::copy(&mut f, &mut gz)).and_then(|_| gz.finish());
    match done {
        Ok(_) => fs::remove_file(path),
        Err(err) => {
            let _ = fs::remove_file(&gz_path);
            Err(err)
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn rotates_and_leaves_other_files_alone() {
        let dir = crate::platform::tests::temp_dir("log");
        fs::write(dir.join("bus-notes.log"), "mine").unwrap();
        let mut f = RotatingFile::new(&dir, "bus", "log", 100);
        for _ in 0..3 {
            f.write(&[b'x'; 60]).unwrap();
            std::thread::sleep(Duration::from_millis(3));
        }
        let names: Vec<String> =
            fs::read_dir(&dir).unwrap().map(|e| e.unwrap().file_name().into_string().unwrap()).collect();
        assert_eq!(names.iter().filter(|n| n.ends_with(".log.gz")).count(), 2, "{names:?}");
        assert_eq!(fs::metadata(dir.join("bus.log")).unwrap().len(), 60);
        assert!(dir.join("bus-notes.log").exists());
        assert!(!is_stamp("bus-notes.log", "bus-", &[".log".into()]));
    }
}
