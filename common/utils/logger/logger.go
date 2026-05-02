package logger

import (
	"os"
	"path/filepath"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

var _logger *zap.Logger

// DebugMode enables debug-level log output when set to true before LogInit.
var DebugMode = false

func init() {
	_logger, _ = zap.NewProduction()
}

// LogInit initialises a rotating file logger.
func LogInit(logPath, logSaveName, logFileExt string) {
	if logPath == "" {
		logPath = "/var/log/6dainas"
	}
	if logSaveName == "" {
		logSaveName = "6dainas"
	}
	if logFileExt == "" {
		logFileExt = "log"
	}

	if err := os.MkdirAll(logPath, 0o755); err != nil {
		return
	}

	logFile := filepath.Join(logPath, logSaveName+"."+logFileExt)

	w := zapcore.AddSync(&lumberjack.Logger{
		Filename:   logFile,
		MaxSize:    100,
		MaxBackups: 5,
		MaxAge:     28,
		Compress:   true,
	})

	encoderCfg := zap.NewProductionEncoderConfig()
	encoderCfg.TimeKey = "ts"
	encoderCfg.EncodeTime = zapcore.ISO8601TimeEncoder

	level := zapcore.InfoLevel
	if DebugMode {
		level = zapcore.DebugLevel
	}

	core := zapcore.NewCore(
		zapcore.NewJSONEncoder(encoderCfg),
		zapcore.NewMultiWriteSyncer(zapcore.AddSync(os.Stdout), w),
		level,
	)

	_logger = zap.New(core, zap.AddCaller(), zap.AddCallerSkip(1))
}

// LogInitConsoleOnly initialises a console-only logger (for CLI tools).
func LogInitConsoleOnly() {
	cfg := zap.NewDevelopmentConfig()
	cfg.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
	l, err := cfg.Build()
	if err == nil {
		_logger = l.WithOptions(zap.AddCallerSkip(1))
	}
}

func Info(msg string, fields ...zap.Field)  { _logger.Info(msg, fields...) }
func Warn(msg string, fields ...zap.Field)  { _logger.Warn(msg, fields...) }
func Error(msg string, fields ...zap.Field) { _logger.Error(msg, fields...) }
func Debug(msg string, fields ...zap.Field) { _logger.Debug(msg, fields...) }
func Fatal(msg string, fields ...zap.Field) { _logger.Fatal(msg, fields...) }
