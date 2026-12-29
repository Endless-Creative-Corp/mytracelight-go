package mytracelightslog

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/debuglog"
)

var (
	sourceKey = "source"
	errorKeys = map[string]struct{}{
		"error": {},
		"err":   {},
	}
)

// uint64LogEntry is used to pass uint64 values without conversion.
// The concrete mytracelight.logEntry type satisfies this interface,
// but it is intentionally not part of the public mytracelight.LogEntry API.
type uint64LogEntry interface {
	Uint64(key string, value uint64) mytracelight.LogEntry
}

func slogAttrToLogEntry(logEntry mytracelight.LogEntry, group string, a slog.Attr) mytracelight.LogEntry {
	key := group + a.Key
	switch a.Value.Kind() {
	case slog.KindAny:
		return logEntry.String(key, fmt.Sprintf("%+v", a.Value.Any()))
	case slog.KindBool:
		return logEntry.Bool(key, a.Value.Bool())
	case slog.KindDuration:
		return logEntry.String(key, a.Value.Duration().String())
	case slog.KindFloat64:
		return logEntry.Float64(key, a.Value.Float64())
	case slog.KindInt64:
		return logEntry.Int64(key, a.Value.Int64())
	case slog.KindString:
		return logEntry.String(key, a.Value.String())
	case slog.KindTime:
		return logEntry.String(key, a.Value.Time().Format(time.RFC3339))
	case slog.KindUint64:
		if e, ok := logEntry.(uint64LogEntry); ok {
			return e.Uint64(key, a.Value.Uint64())
		}
		debuglog.Println("Internal error: log entry does not implement unsigned int conversion")
		return logEntry
	case slog.KindLogValuer:
		return logEntry.String(key, a.Value.LogValuer().LogValue().String())
	case slog.KindGroup:
		// Handle nested group attributes
		groupPrefix := key
		if groupPrefix != "" {
			groupPrefix += "."
		}
		for _, subAttr := range a.Value.Group() {
			logEntry = slogAttrToLogEntry(logEntry, groupPrefix, subAttr)
		}
		return logEntry
	}

	debuglog.Printf("Invalid type: dropping attribute with key: %v and value: %v", a.Key, a.Value)
	return logEntry
}
