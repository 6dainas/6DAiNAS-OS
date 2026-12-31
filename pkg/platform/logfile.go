package platform

import (
	"path/filepath"

	"gopkg.in/natefinch/lumberjack.v2"
)

// LogRetentionDays is how long the services keep their rotated log files.
// CasaOS-Common's logger deletes them after one day, too soon to look into a
// problem that someone reports a few days later (#63).
const LogRetentionDays = 14

// LogFile returns the rotating log file <dir>/<name>.<ext>. A file is rotated
// at 10 MB and compressed; at most 60 old files are kept.
func LogFile(dir, name, ext string) *lumberjack.Logger {
	return &lumberjack.Logger{
		Filename:   filepath.Join(dir, name+"."+ext),
		MaxSize:    10,
		MaxBackups: 60,
		MaxAge:     LogRetentionDays,
		Compress:   true,
	}
}
