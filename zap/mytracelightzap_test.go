package mytracelightzap

import (
	"context"
	"testing"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/testutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func newMockTransport() (context.Context, *mytracelight.MockTransport) {
	ctx := context.Background()
	mockTransport := &mytracelight.MockTransport{}
	mockClient, _ := mytracelight.NewClient(mytracelight.ClientOptions{
		Dsn:       "https://public@example.com/1",
		Transport: mockTransport,
	})
	hub := mytracelight.CurrentHub()
	hub.BindClient(mockClient)
	ctx = mytracelight.SetHubOnContext(ctx, hub)
	return ctx, mockTransport
}

func TestMyTraceLightCore_Enabled(t *testing.T) {
	tests := map[string]struct {
		logLevels  []zapcore.Level
		checkLevel zapcore.Level
		expected   bool
	}{
		"Debug enabled": {
			logLevels:  []zapcore.Level{zapcore.DebugLevel, zapcore.InfoLevel},
			checkLevel: zapcore.DebugLevel,
			expected:   true,
		},
		"Debug not enabled": {
			logLevels:  []zapcore.Level{zapcore.InfoLevel, zapcore.WarnLevel},
			checkLevel: zapcore.DebugLevel,
			expected:   false,
		},
		"Error in all levels": {
			logLevels:  []zapcore.Level{zapcore.DebugLevel, zapcore.InfoLevel, zapcore.WarnLevel, zapcore.ErrorLevel},
			checkLevel: zapcore.ErrorLevel,
			expected:   true,
		},
		"Empty levels": {
			logLevels:  []zapcore.Level{},
			checkLevel: zapcore.InfoLevel,
			expected:   false,
		},
		"Only fatal": {
			logLevels:  []zapcore.Level{zapcore.FatalLevel},
			checkLevel: zapcore.FatalLevel,
			expected:   true,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			ctx, _ := newMockTransport()
			core := NewMyTraceLightCore(ctx, Option{Level: tt.logLevels})
			assert.Equal(t, tt.expected, core.Enabled(tt.checkLevel))
		})
	}
}

func TestMyTraceLightCore_DefaultOptions(t *testing.T) {
	ctx, _ := newMockTransport()
	core := NewMyTraceLightCore(ctx, Option{})

	assert.True(t, core.Enabled(zapcore.DebugLevel))
	assert.True(t, core.Enabled(zapcore.InfoLevel))
	assert.True(t, core.Enabled(zapcore.WarnLevel))
	assert.True(t, core.Enabled(zapcore.ErrorLevel))
	assert.True(t, core.Enabled(zapcore.DPanicLevel))
	assert.True(t, core.Enabled(zapcore.PanicLevel))
	assert.True(t, core.Enabled(zapcore.FatalLevel))

	assert.Equal(t, 5*time.Second, core.option.FlushTimeout)
}

func TestMyTraceLightCore_With(t *testing.T) {
	ctx, _ := newMockTransport()
	core := NewMyTraceLightCore(ctx, Option{})

	newCore := core.With([]zapcore.Field{
		zap.String("service", "test-service"),
		zap.Int("version", 1),
	})

	mytracelightCore := newCore.(*MyTraceLightCore)
	assert.Len(t, mytracelightCore.fields, 2)
	assert.Equal(t, "service", mytracelightCore.fields[0].Key)
	assert.Equal(t, "version", mytracelightCore.fields[1].Key)

	assert.Len(t, core.fields, 0)
}

func TestMyTraceLightCore_WithChained(t *testing.T) {
	ctx, _ := newMockTransport()
	core := NewMyTraceLightCore(ctx, Option{})

	newCore := core.
		With([]zapcore.Field{zap.String("field1", "value1")}).
		With([]zapcore.Field{zap.String("field2", "value2")}).
		With([]zapcore.Field{zap.String("field3", "value3")})

	mytracelightCore := newCore.(*MyTraceLightCore)
	assert.Len(t, mytracelightCore.fields, 3)
}

func TestMyTraceLightCore_Check(t *testing.T) {
	ctx, _ := newMockTransport()
	core := NewMyTraceLightCore(ctx, Option{
		Level: []zapcore.Level{zapcore.InfoLevel, zapcore.ErrorLevel},
	})

	entry := zapcore.Entry{
		Level:   zapcore.InfoLevel,
		Message: "test message",
	}

	ce := &zapcore.CheckedEntry{}
	result := core.Check(entry, ce)
	assert.NotNil(t, result)

	entry.Level = zapcore.DebugLevel
	ce = &zapcore.CheckedEntry{}
	result = core.Check(entry, ce)
	assert.Equal(t, ce, result)
}

func TestMyTraceLightCore_Write(t *testing.T) {
	ctx, mockTransport := newMockTransport()
	core := NewMyTraceLightCore(ctx, Option{
		Level: []zapcore.Level{zapcore.InfoLevel},
	})

	entry := zapcore.Entry{
		Level:   zapcore.InfoLevel,
		Message: "test log message",
		Time:    time.Now(),
	}

	fields := []zapcore.Field{
		zap.String("key", "value"),
		zap.Int("count", 42),
	}

	err := core.Write(entry, fields)
	assert.NoError(t, err)

	mytracelight.Flush(testutils.FlushTimeout())

	events := mockTransport.Events()
	require.Equal(t, 1, len(events))
	require.NotEmpty(t, events[0].Logs)

	log := events[0].Logs[0]
	assert.Equal(t, "test log message", log.Body)
	assert.Equal(t, mytracelight.LogLevelInfo, log.Level)

	keyAttr, found := log.Attributes["key"]
	assert.True(t, found)
	assert.Equal(t, "value", keyAttr.AsInterface())

	countAttr, found := log.Attributes["count"]
	assert.True(t, found)
	assert.Equal(t, int64(42), countAttr.AsInterface())
}

func TestMyTraceLightCore_WriteWithAccumulatedFields(t *testing.T) {
	ctx, mockTransport := newMockTransport()
	core := NewMyTraceLightCore(ctx, Option{
		Level: []zapcore.Level{zapcore.InfoLevel},
	})

	coreWithFields := core.With([]zapcore.Field{
		zap.String("service", "my-service"),
	})

	entry := zapcore.Entry{
		Level:   zapcore.InfoLevel,
		Message: "test with accumulated fields",
		Time:    time.Now(),
	}

	additionalFields := []zapcore.Field{
		zap.String("request_id", "123"),
	}

	err := coreWithFields.Write(entry, additionalFields)
	assert.NoError(t, err)

	mytracelight.Flush(testutils.FlushTimeout())

	events := mockTransport.Events()
	require.Equal(t, 1, len(events))
	require.NotEmpty(t, events[0].Logs)

	log := events[0].Logs[0]

	serviceAttr, found := log.Attributes["service"]
	assert.True(t, found)
	assert.Equal(t, "my-service", serviceAttr.AsInterface())

	reqIDAttr, found := log.Attributes["request_id"]
	assert.True(t, found)
	assert.Equal(t, "123", reqIDAttr.AsInterface())
}

func TestMyTraceLightCore_WriteWithCaller(t *testing.T) {
	ctx, mockTransport := newMockTransport()
	core := NewMyTraceLightCore(ctx, Option{
		Level:     []zapcore.Level{zapcore.InfoLevel},
		AddCaller: true,
	})

	entry := zapcore.Entry{
		Level:   zapcore.InfoLevel,
		Message: "test with caller",
		Time:    time.Now(),
		Caller: zapcore.EntryCaller{
			Defined:  true,
			File:     "/path/to/file.go",
			Line:     42,
			Function: "myFunction",
		},
	}

	err := core.Write(entry, nil)
	assert.NoError(t, err)

	mytracelight.Flush(testutils.FlushTimeout())

	events := mockTransport.Events()
	require.Equal(t, 1, len(events))
	require.NotEmpty(t, events[0].Logs)

	log := events[0].Logs[0]

	fileAttr, found := log.Attributes["code.filepath"]
	assert.True(t, found)
	assert.Equal(t, "/path/to/file.go", fileAttr.AsInterface())

	lineAttr, found := log.Attributes["code.lineno"]
	assert.True(t, found)
	assert.Equal(t, int64(42), lineAttr.AsInterface())

	funcAttr, found := log.Attributes["code.function"]
	assert.True(t, found)
	assert.Equal(t, "myFunction", funcAttr.AsInterface())
}

func TestMyTraceLightCore_WriteWithLoggerName(t *testing.T) {
	ctx, mockTransport := newMockTransport()
	core := NewMyTraceLightCore(ctx, Option{
		Level: []zapcore.Level{zapcore.InfoLevel},
	})

	entry := zapcore.Entry{
		Level:      zapcore.InfoLevel,
		Message:    "test with logger name",
		LoggerName: "my.logger.name",
		Time:       time.Now(),
	}

	err := core.Write(entry, nil)
	assert.NoError(t, err)

	mytracelight.Flush(testutils.FlushTimeout())

	events := mockTransport.Events()
	require.Equal(t, 1, len(events))
	require.NotEmpty(t, events[0].Logs)

	log := events[0].Logs[0]

	nameAttr, found := log.Attributes["logger.name"]
	assert.True(t, found)
	assert.Equal(t, "my.logger.name", nameAttr.AsInterface())
}

func TestMyTraceLightCore_WriteWithStack(t *testing.T) {
	ctx, mockTransport := newMockTransport()
	core := NewMyTraceLightCore(ctx, Option{
		Level: []zapcore.Level{zapcore.ErrorLevel},
	})

	entry := zapcore.Entry{
		Level:   zapcore.ErrorLevel,
		Message: "error with stack",
		Time:    time.Now(),
		Stack:   "goroutine 1 [running]:\nmain.main()\n\t/path/to/main.go:10",
	}

	err := core.Write(entry, nil)
	assert.NoError(t, err)

	mytracelight.Flush(testutils.FlushTimeout())

	events := mockTransport.Events()
	require.Equal(t, 1, len(events))
	require.NotEmpty(t, events[0].Logs)

	log := events[0].Logs[0]

	stackAttr, found := log.Attributes["exception.stacktrace"]
	assert.True(t, found)
	assert.Contains(t, stackAttr.AsInterface(), "goroutine 1")
}

func TestMyTraceLightCore_LogLevels(t *testing.T) {
	tests := []struct {
		name          string
		zapLevel      zapcore.Level
		expectedLevel mytracelight.LogLevel
	}{
		{
			name:          "Debug level",
			zapLevel:      zapcore.DebugLevel,
			expectedLevel: mytracelight.LogLevelDebug,
		},
		{
			name:          "Info level",
			zapLevel:      zapcore.InfoLevel,
			expectedLevel: mytracelight.LogLevelInfo,
		},
		{
			name:          "Warn level",
			zapLevel:      zapcore.WarnLevel,
			expectedLevel: mytracelight.LogLevelWarn,
		},
		{
			name:          "Error level",
			zapLevel:      zapcore.ErrorLevel,
			expectedLevel: mytracelight.LogLevelError,
		},
		{
			name:          "DPanic level",
			zapLevel:      zapcore.DPanicLevel,
			expectedLevel: mytracelight.LogLevelError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, mockTransport := newMockTransport()
			core := NewMyTraceLightCore(ctx, Option{
				Level: []zapcore.Level{tt.zapLevel},
			})

			entry := zapcore.Entry{
				Level:   tt.zapLevel,
				Message: "test message",
				Time:    time.Now(),
			}

			err := core.Write(entry, nil)
			assert.NoError(t, err)

			mytracelight.Flush(testutils.FlushTimeout())

			events := mockTransport.Events()
			require.Equal(t, 1, len(events))
			require.NotEmpty(t, events[0].Logs)

			assert.Equal(t, tt.expectedLevel, events[0].Logs[0].Level)
		})
	}
}

func TestMyTraceLightCore_Origin(t *testing.T) {
	ctx, mockTransport := newMockTransport()
	core := NewMyTraceLightCore(ctx, Option{
		Level: []zapcore.Level{zapcore.InfoLevel},
	})

	entry := zapcore.Entry{
		Level:   zapcore.InfoLevel,
		Message: "test origin",
		Time:    time.Now(),
	}

	err := core.Write(entry, nil)
	assert.NoError(t, err)

	mytracelight.Flush(testutils.FlushTimeout())

	events := mockTransport.Events()
	require.Equal(t, 1, len(events))
	require.NotEmpty(t, events[0].Logs)

	originAttr, found := events[0].Logs[0].Attributes["mytracelight.origin"]
	assert.True(t, found)
	assert.Equal(t, ZapOrigin, originAttr.AsInterface())
}

func TestMyTraceLightCore_Integration(t *testing.T) {
	ctx, mockTransport := newMockTransport()
	mytracelightCore := NewMyTraceLightCore(ctx, Option{
		Level:     []zapcore.Level{zapcore.InfoLevel, zapcore.WarnLevel, zapcore.ErrorLevel},
		AddCaller: true,
	})

	logger := zap.New(mytracelightCore)
	logger.Info("user logged in", zap.String("user_id", "123"), zap.String("ip", "192.168.1.1"))
	logger.Warn("high memory usage", zap.Float64("usage_percent", 85.5))

	mytracelight.Flush(testutils.FlushTimeout())

	events := mockTransport.Events()
	require.Equal(t, 1, len(events))
	require.Equal(t, 2, len(events[0].Logs))

	log1 := events[0].Logs[0]
	assert.Equal(t, "user logged in", log1.Body)
	assert.Equal(t, mytracelight.LogLevelInfo, log1.Level)

	userIDAttr, found := log1.Attributes["user_id"]
	assert.True(t, found)
	assert.Equal(t, "123", userIDAttr.AsInterface())

	// Check second log
	log2 := events[0].Logs[1]
	assert.Equal(t, "high memory usage", log2.Body)
	assert.Equal(t, mytracelight.LogLevelWarn, log2.Level)

	usageAttr, found := log2.Attributes["usage_percent"]
	assert.True(t, found)
	assert.Equal(t, 85.5, usageAttr.AsInterface())
}

func TestMyTraceLightCore_IntegrationWithTee(t *testing.T) {
	ctx, mockTransport := newMockTransport()
	mytracelightCore := NewMyTraceLightCore(ctx, Option{
		Level: []zapcore.Level{zapcore.WarnLevel, zapcore.ErrorLevel},
	})

	// Create a tee with both a noop core and mytracelight core
	// This simulates the common pattern of logging to console AND mytracelight
	combinedCore := zapcore.NewTee(
		zapcore.NewNopCore(),
		mytracelightCore,
	)

	logger := zap.New(combinedCore)
	logger.Debug("debug message")
	logger.Info("info message")
	logger.Warn("warning message")
	logger.Error("error message")

	mytracelight.Flush(testutils.FlushTimeout())

	events := mockTransport.Events()
	require.Equal(t, 1, len(events))
	require.Equal(t, 2, len(events[0].Logs))

	assert.Equal(t, "warning message", events[0].Logs[0].Body)
	assert.Equal(t, "error message", events[0].Logs[1].Body)
}

func TestMyTraceLightCore_IntegrationWithSugaredLogger(t *testing.T) {
	ctx, mockTransport := newMockTransport()
	mytracelightCore := NewMyTraceLightCore(ctx, Option{
		Level: []zapcore.Level{zapcore.InfoLevel},
	})

	logger := zap.New(mytracelightCore).Sugar()
	logger.Infow("request processed",
		"method", "GET",
		"path", "/api/users",
		"status", 200,
	)

	mytracelight.Flush(testutils.FlushTimeout())

	events := mockTransport.Events()
	require.Equal(t, 1, len(events))
	require.NotEmpty(t, events[0].Logs)

	log := events[0].Logs[0]
	assert.Equal(t, "request processed", log.Body)

	methodAttr, found := log.Attributes["method"]
	assert.True(t, found)
	assert.Equal(t, "GET", methodAttr.AsInterface())

	statusAttr, found := log.Attributes["status"]
	assert.True(t, found)
	assert.Equal(t, int64(200), statusAttr.AsInterface())
}

func TestMyTraceLightCore_Sync(t *testing.T) {
	ctx, _ := newMockTransport()
	core := NewMyTraceLightCore(ctx, Option{
		FlushTimeout: 50 * time.Millisecond,
	})

	err := core.Sync()
	assert.NoError(t, err)
}

func TestMyTraceLightCore_ContextField(t *testing.T) {
	ctx, _ := newMockTransport()

	span := mytracelight.StartSpan(ctx, "test.operation")
	newCtx := span.Context()
	defer span.Finish()

	core := NewMyTraceLightCore(ctx, Option{
		Level: []zapcore.Level{zapcore.InfoLevel},
	})
	coreWithCtx := core.With([]zapcore.Field{
		Context(newCtx),
	})
	mytracelightCore := coreWithCtx.(*MyTraceLightCore)

	assert.Equal(t, newCtx, mytracelightCore.ctx)
	assert.Len(t, mytracelightCore.fields, 0)
}

func TestMyTraceLightCore_ContextFieldWithOtherFields(t *testing.T) {
	ctx, _ := newMockTransport()
	span := mytracelight.StartSpan(ctx, "test.operation")
	newCtx := span.Context()
	defer span.Finish()

	core := NewMyTraceLightCore(ctx, Option{
		Level: []zapcore.Level{zapcore.InfoLevel},
	})

	coreWithCtx := core.With([]zapcore.Field{
		zap.String("service", "test-service"),
		Context(newCtx),
		zap.Int("version", 1),
	})
	mytracelightCore := coreWithCtx.(*MyTraceLightCore)

	assert.Equal(t, newCtx, mytracelightCore.ctx)
	assert.Len(t, mytracelightCore.fields, 2)
	assert.Equal(t, "service", mytracelightCore.fields[0].Key)
	assert.Equal(t, "version", mytracelightCore.fields[1].Key)
}

func TestMyTraceLightCore_ContextFieldInLogger(t *testing.T) {
	ctx, mockTransport := newMockTransport()

	span := mytracelight.StartTransaction(ctx, "test-transaction")
	txnCtx := span.Context()
	defer span.Finish()

	logger := zap.New(NewMyTraceLightCore(context.Background(), Option{
		Level: []zapcore.Level{zapcore.InfoLevel},
	}))
	logger = logger.With(Context(txnCtx))
	logger.Info("test message with trace context", zap.String("key", "value"))
	mytracelight.Flush(testutils.FlushTimeout())

	events := mockTransport.Events()
	require.Equal(t, 1, len(events))
	require.NotEmpty(t, events[0].Logs)

	log := events[0].Logs[0]
	assert.Equal(t, "test message with trace context", log.Body)

	keyAttr, found := log.Attributes["key"]
	assert.True(t, found)
	assert.Equal(t, "value", keyAttr.AsInterface())
	assert.Equal(t, span.TraceID, events[0].Logs[0].TraceID)
	assert.Equal(t, span.SpanID, events[0].Logs[0].SpanID)
}
