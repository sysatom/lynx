// Package flog provides structured logging for Lynx, built on zerolog.
// It mirrors flowbot's pkg/flog: a global logger configured once via Init,
// per-module levels, optional file output with lumberjack rotation, and an
// in-memory ring of recent errors for the health page.
package flog

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/adrg/xdg"
	"github.com/bytedance/sonic"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/pkgerrors"
	"gopkg.in/natefinch/lumberjack.v2"
)

var (
	stateMu  sync.RWMutex
	l        = zerolog.New(os.Stdout).With().Timestamp().Logger().Level(zerolog.InfoLevel)
	sampled  = l
	callerOn atomic.Bool
	stackOn  atomic.Bool
	inited   atomic.Bool

	moduleLogs sync.Map // map[string]*zerolog.Logger
	moduleLvls sync.Map // map[string]zerolog.Level
	defaultLvl = zerolog.InfoLevel

	zerologGlobalsInit sync.Once
)

// ErrorEntry represents a recorded error log entry for health display.
type ErrorEntry struct {
	Time    time.Time `json:"time"`
	Message string    `json:"message"`
	Caller  string    `json:"caller,omitempty"`
}

const errorBufferCapacity = 50

var (
	errorBuf    = make([]ErrorEntry, 0, errorBufferCapacity)
	errorBufMu  sync.Mutex
	errorBufPos int
)

func recordError(err error) {
	if err == nil {
		return
	}
	entry := ErrorEntry{Time: time.Now(), Message: err.Error()}
	if _, file, line, ok := runtime.Caller(3); ok {
		entry.Caller = filepath.Base(file) + ":" + strconv.Itoa(line)
	}
	errorBufMu.Lock()
	defer errorBufMu.Unlock()
	if len(errorBuf) < errorBufferCapacity {
		errorBuf = append(errorBuf, entry)
	} else {
		errorBuf[errorBufPos%errorBufferCapacity] = entry
	}
	errorBufPos++
}

// RecentErrors returns a copy of recent error entries, oldest first.
func RecentErrors() []ErrorEntry {
	errorBufMu.Lock()
	defer errorBufMu.Unlock()
	if len(errorBuf) < errorBufferCapacity {
		result := make([]ErrorEntry, len(errorBuf))
		copy(result, errorBuf)
		return result
	}
	start := errorBufPos % errorBufferCapacity
	result := make([]ErrorEntry, 0, errorBufferCapacity)
	for i := range errorBufferCapacity {
		result = append(result, errorBuf[(start+i)%errorBufferCapacity])
	}
	return result
}

// Options holds logging configuration passed into Init by process
// entrypoints. It is a leaf-package type: flog does not import
// pkg/config. Config is an alias for existing call sites.
type Options struct {
	Level       string
	Caller      bool
	StackTrace  bool
	JSONOutput  bool
	FileLog     bool
	FileLogPath string
	ModuleLevel map[string]string
	Sampling    *SamplingConfig
	Rotation    *RotationConfig
}

// Config is an alias for Options.
type Config = Options

// SamplingConfig controls log sampling to reduce noise from high-frequency log points.
type SamplingConfig struct {
	Burst  int
	Period time.Duration
}

// RotationConfig controls log file rotation via lumberjack.
type RotationConfig struct {
	MaxSize    int
	MaxAge     int
	MaxBackups int
	Compress   bool
}

// Init initializes the logging subsystem from cfg. It may be called again to
// reconfigure (for example from a fresh fx graph in tests).
func Init(cfg Config) {
	zerologGlobalsInit.Do(func() {
		zerolog.ErrorStackMarshaler = pkgerrors.MarshalStack
		zerolog.InterfaceMarshalFunc = sonic.Marshal
	})

	callerOn.Store(cfg.Caller)
	stackOn.Store(cfg.StackTrace)

	var writers []io.Writer
	if cfg.JSONOutput {
		writers = append(writers, os.Stdout)
	} else {
		writers = append(writers, zerolog.ConsoleWriter{
			Out:        os.Stdout,
			TimeFormat: time.DateTime,
			NoColor:    true,
			FormatLevel: func(i any) string {
				return fmt.Sprintf("%s", i)
			},
		})
	}

	if cfg.FileLog {
		logPath := cfg.FileLogPath
		if logPath == "" {
			dir := filepath.Join(xdg.ConfigHome, "lynx")
			if err := os.MkdirAll(dir, 0o750); err != nil {
				Err(fmt.Errorf("flog: create log dir: %w", err))
			} else {
				logPath = filepath.Join(dir, "lynx.log")
			}
		}
		if logPath != "" {
			if cfg.Rotation != nil && cfg.Rotation.MaxSize > 0 {
				writers = append(writers, &lumberjack.Logger{
					Filename:   logPath,
					MaxSize:    cfg.Rotation.MaxSize,
					MaxAge:     cfg.Rotation.MaxAge,
					MaxBackups: cfg.Rotation.MaxBackups,
					Compress:   cfg.Rotation.Compress,
				})
			} else if f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err != nil {
				Err(fmt.Errorf("flog: open log file: %w", err))
			} else {
				writers = append(writers, f)
			}
		}
	}

	multi := zerolog.MultiLevelWriter(writers...)

	stateMu.Lock()
	defaultLvl = zerologLevel(cfg.Level)
	l = zerolog.New(multi).With().Timestamp().Logger().Level(defaultLvl)
	moduleLogs.Clear()
	moduleLvls.Clear()
	inited.Store(true)
	for name, lvlStr := range cfg.ModuleLevel {
		setModuleLevelLocked(name, lvlStr)
	}
	if cfg.Sampling != nil && cfg.Sampling.Burst > 0 {
		period := cfg.Sampling.Period
		if period == 0 {
			period = time.Second
		}
		burst := uint32(1)
		if cfg.Sampling.Burst > 1 {
			burst = uint32(cfg.Sampling.Burst)
		}
		sampled = l.Sample(&zerolog.BurstSampler{Burst: burst, Period: period})
	} else {
		sampled = l
	}
	stateMu.Unlock()

	syncGlobalLevel()
}

// Initialized reports whether Init has run.
func Initialized() bool { return inited.Load() }

// GetLogger returns the underlying zerolog.Logger.
func GetLogger() zerolog.Logger {
	stateMu.RLock()
	defer stateMu.RUnlock()
	return l
}

// Module returns a logger tagged with a module field carrying name, at
// the configured per-module log level.
func Module(name string) *zerolog.Logger {
	if lgr, ok := moduleLogs.Load(name); ok {
		if log, ok := lgr.(*zerolog.Logger); ok {
			return log
		}
	}
	stateMu.RLock()
	lg := l.With().Str("module", name).Logger()
	stateMu.RUnlock()
	return &lg
}

// Sampled returns a logger with burst sampling applied.
func Sampled() *zerolog.Logger {
	stateMu.RLock()
	s := sampled
	stateMu.RUnlock()
	return &s
}

// Log level names accepted by Config.Level and SetLevel.
const (
	DebugLevel = "debug"
	InfoLevel  = "info"
	WarnLevel  = "warn"
	ErrorLevel = "error"
	FatalLevel = "fatal"
	PanicLevel = "panic"
)

func setModuleLevelLocked(name, lvlStr string) {
	lvl := zerologLevel(lvlStr)
	moduleLvls.Store(name, lvl)
	ml := l.With().Str("module", name).Logger().Level(lvl)
	moduleLogs.Store(name, &ml)
}

func syncGlobalLevel() {
	stateMu.RLock()
	minLvl := defaultLvl
	stateMu.RUnlock()
	moduleLvls.Range(func(_, v any) bool {
		if lvl, ok := v.(zerolog.Level); ok && lvl < minLvl {
			minLvl = lvl
		}
		return true
	})
	zerolog.SetGlobalLevel(minLvl)
}

func mustCaller() bool {
	if callerOn.Load() {
		return true
	}
	return zerolog.GlobalLevel() <= zerolog.DebugLevel
}

func mustStack() bool { return stackOn.Load() }

// baseEvent returns a raw event at lvl from the current global logger.
func baseEvent(lvl zerolog.Level) *zerolog.Event {
	stateMu.RLock()
	defer stateMu.RUnlock()
	switch lvl {
	case zerolog.DebugLevel:
		return l.Debug()
	case zerolog.WarnLevel:
		return l.Warn()
	case zerolog.ErrorLevel:
		return l.Error()
	case zerolog.FatalLevel:
		return l.Fatal()
	default:
		return l.Info()
	}
}

// DebugEvt returns a Debug-level event pre-configured with caller info.
func DebugEvt() *zerolog.Event {
	evt := baseEvent(zerolog.DebugLevel)
	if mustCaller() {
		evt = evt.Caller(1)
	}
	return evt
}

// InfoEvt returns an Info-level event pre-configured with caller info.
func InfoEvt() *zerolog.Event {
	evt := baseEvent(zerolog.InfoLevel)
	if mustCaller() {
		evt = evt.Caller(1)
	}
	return evt
}

// WarnEvt returns a Warn-level event pre-configured with caller info.
func WarnEvt() *zerolog.Event {
	evt := baseEvent(zerolog.WarnLevel)
	if mustCaller() {
		evt = evt.Caller(1)
	}
	return evt
}

// ErrorEvt returns an Error-level event pre-configured with caller and stack info.
func ErrorEvt() *zerolog.Event {
	evt := baseEvent(zerolog.ErrorLevel)
	if mustCaller() {
		evt = evt.Caller(1)
	}
	if mustStack() {
		evt = evt.Stack()
	}
	return evt
}

func addFields(evt *zerolog.Event, fields map[string]any) {
	for k, v := range fields {
		evt.Any(k, v)
	}
}

// DebugFields logs a debug message with structured fields.
func DebugFields(msg string, fields map[string]any) {
	evt := DebugEvt()
	addFields(evt, fields)
	evt.Msg(msg)
}

// InfoFields logs an info message with structured fields.
func InfoFields(msg string, fields map[string]any) {
	evt := InfoEvt()
	addFields(evt, fields)
	evt.Msg(msg)
}

// WarnFields logs a warning message with structured fields.
func WarnFields(msg string, fields map[string]any) {
	evt := WarnEvt()
	addFields(evt, fields)
	evt.Msg(msg)
}

// ErrFields logs an error with structured fields.
func ErrFields(err error, msg string, fields map[string]any) {
	recordError(err)
	evt := ErrorEvt().Err(err)
	addFields(evt, fields)
	evt.Msg(msg)
}

// Debug logs a formatted debug message.
func Debug(format string, a ...any) { DebugEvt().Msgf(format, a...) }

// Info logs a formatted info message.
func Info(format string, a ...any) { InfoEvt().Msgf(format, a...) }

// Warn logs a formatted warning message.
func Warn(format string, a ...any) { WarnEvt().Msgf(format, a...) }

// Err logs an error without triggering alarm.
func Err(err error) {
	recordError(err)
	ErrorEvt().Err(err).Msg("error occurred")
}

// Fatal logs a formatted fatal message and exits the program.
func Fatal(format string, a ...any) {
	evt := baseEvent(zerolog.FatalLevel)
	if mustCaller() {
		evt = evt.Caller(1)
	}
	evt.Msgf(format, a...)
}

func zerologLevel(level string) zerolog.Level {
	switch level {
	case DebugLevel:
		return zerolog.DebugLevel
	case WarnLevel:
		return zerolog.WarnLevel
	case ErrorLevel:
		return zerolog.ErrorLevel
	case FatalLevel:
		return zerolog.FatalLevel
	case PanicLevel:
		return zerolog.PanicLevel
	default:
		return zerolog.InfoLevel
	}
}
