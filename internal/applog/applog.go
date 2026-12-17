// Package applog is the app's and session server's leveled logging. Only
// messages at or above the configured level reach the standard logger,
// which writes them to app.log / server.log as well as standard error.
// The default level is Error: users see only failures unless they raise
// the level from the Developer menu to reproduce a problem.
package applog

import (
	"log"
	"strings"
	"sync/atomic"
)

// Level is a log level; higher levels include everything below them.
type Level int32

const (
	Error Level = iota
	Warn
	Info
	Debug
)

var current atomic.Int32

// Parse returns the level named by s, defaulting to Error for an empty or
// unknown name.
func Parse(s string) Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "warn", "warning":
		return Warn
	case "info":
		return Info
	case "debug":
		return Debug
	default:
		return Error
	}
}

// String returns the setting name of the level.
func (l Level) String() string {
	switch l {
	case Warn:
		return "warn"
	case Info:
		return "info"
	case Debug:
		return "debug"
	default:
		return "error"
	}
}

// Set changes the level messages must reach to be written.
func Set(level Level) { current.Store(int32(level)) }

// Get returns the current level.
func Get() Level { return Level(current.Load()) }

// Enabled reports whether messages of level are written.
func Enabled(level Level) bool { return level <= Get() }

var prefixes = [...]string{"ERROR", "WARN", "INFO", "DEBUG"}

func logf(level Level, format string, args ...any) {
	if !Enabled(level) {
		return
	}
	log.Printf("["+prefixes[level]+"] "+format, args...)
}

// Errorf logs an error: an operation failed or a bug was hit.
func Errorf(format string, args ...any) { logf(Error, format, args...) }

// Warnf logs a warning: the app fell back or ignored an invalid setting.
func Warnf(format string, args ...any) { logf(Warn, format, args...) }

// Infof logs a notable lifecycle event.
func Infof(format string, args ...any) { logf(Info, format, args...) }

// Debugf logs details useful when reproducing a problem.
func Debugf(format string, args ...any) { logf(Debug, format, args...) }
