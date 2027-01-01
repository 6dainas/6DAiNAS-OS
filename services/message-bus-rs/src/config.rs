//! `message-bus.conf`, the same file the Go service reads.

use std::path::{Path, PathBuf};
use std::{fs, io};

use crate::platform;

const SAMPLE: &str = include_str!("../../message-bus/build/sysroot/etc/6dainas-os/message-bus.conf.sample");

#[derive(Debug, Clone, PartialEq)]
pub struct Config {
    pub runtime_path: PathBuf,
    pub log_path: PathBuf,
    pub log_name: String,
    pub log_ext: String,
    pub db_path: PathBuf,
}

impl Config {
    /// Reads `path`, writing the sample there first if it is missing.
    pub fn load(path: &Path) -> io::Result<Self> {
        if !path.exists() {
            println!("config file not exist, create it");
            write_atomic(path, SAMPLE.as_bytes())?;
        }
        Ok(Self::parse(&fs::read_to_string(path)?))
    }

    fn parse(text: &str) -> Self {
        let mut c = Self {
            runtime_path: platform::runtime_dir(),
            log_path: platform::log_dir(),
            log_name: "message-bus".into(),
            log_ext: "log".into(),
            db_path: platform::data_dir(),
        };
        let mut section = String::new();
        for line in text.trim_start_matches('\u{feff}').lines() {
            let line = line.trim();
            if line.is_empty() || line.starts_with(['#', ';']) {
                continue;
            }
            if let Some(name) = line.strip_prefix('[') {
                section = name.split(']').next().unwrap_or("").trim().to_string();
                continue;
            }
            let Some((key, value)) = line.split_once(['=', ':']) else {
                continue;
            };
            let value = clean_value(value);
            // Like the Go service, an empty value keeps the default.
            if value.is_empty() {
                continue;
            }
            match (section.as_str(), key.trim()) {
                ("common", "RuntimePath") => c.runtime_path = value.into(),
                ("app", "LogPath") => c.log_path = value.into(),
                ("app", "LogSaveName") => c.log_name = value.into(),
                ("app", "LogFileExt") => c.log_ext = value.into(),
                ("app", "DBPath") => c.db_path = value.into(),
                _ => {}
            }
        }
        c
    }
}

/// Removes surrounding quotes, or else an inline comment.
fn clean_value(value: &str) -> &str {
    let value = value.trim();
    for q in ['"', '\'', '`'] {
        if let Some(rest) = value.strip_prefix(q)
            && let Some(end) = rest.find(q)
        {
            return &rest[..end];
        }
    }
    match value.find([';', '#']) {
        Some(at) => value[..at].trim_end(),
        None => value,
    }
}

/// Writes a complete file or none: a crash never leaves a partial config.
fn write_atomic(path: &Path, data: &[u8]) -> io::Result<()> {
    if let Some(dir) = path.parent() {
        fs::create_dir_all(dir)?;
    }
    let mut tmp = path.as_os_str().to_owned();
    tmp.push(format!(".tmp-{}", std::process::id()));
    let file = fs::File::create(&tmp)?;
    let done = io::Write::write_all(&mut &file, data)
        .and_then(|()| file.sync_all())
        .and_then(|()| fs::rename(&tmp, path));
    if done.is_err() {
        let _ = fs::remove_file(&tmp);
    }
    done
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn reads_values_and_keeps_defaults() {
        let c = Config::parse(
            "# x\n[common]\nRuntimePath = /run/a ; note\n[app]\nLogPath=\"/l#1\"\nDBPath=\nOther=1\n",
        );
        assert_eq!(c.runtime_path, Path::new("/run/a"));
        assert_eq!(c.log_path, Path::new("/l#1"));
        assert_eq!(c.db_path, platform::data_dir());
        assert_eq!(c.log_name, "message-bus");
    }

    #[test]
    fn sample_parses() {
        assert_eq!(Config::parse(SAMPLE).log_ext, "log");
    }
}
