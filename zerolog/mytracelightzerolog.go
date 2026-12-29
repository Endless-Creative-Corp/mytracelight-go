package mytracelightzerolog

import (
	"encoding/json"
	"errors"
	"io"
	"time"

	mytracelight "github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/buger/jsonparser"
	"github.com/rs/zerolog"
)

// A large portion of this implementation has been taken from https://github.com/archdx/zerolog-mytracelight/blob/master/writer.go

var (
	// ErrFlushTimeout is returned when the flush operation times out.
	ErrFlushTimeout = errors.New("mytracelightzerolog flush timeout")

	// levels maps zerolog levels to mytracelight levels.
	levelsMapping = map[zerolog.Level]mytracelight.Level{
		zerolog.TraceLevel: mytracelight.LevelDebug,
		zerolog.DebugLevel: mytracelight.LevelDebug,
		zerolog.InfoLevel:  mytracelight.LevelInfo,
		zerolog.WarnLevel:  mytracelight.LevelWarning,
		zerolog.ErrorLevel: mytracelight.LevelError,
		zerolog.FatalLevel: mytracelight.LevelFatal,
		zerolog.PanicLevel: mytracelight.LevelFatal,
	}

	// Ensure that the Writer implements the io.WriteCloser interface.
	_ = io.WriteCloser(new(Writer))

	now = time.Now
)

// The identifier of the Zerolog SDK.
const sdkIdentifier = "mytracelight.go.zerolog"

// These default log field keys are used to pass specific metadata in a way that
// MyTraceLight understands. If they are found in the log fields, and the value is of
// the expected datatype, it will be converted from a generic field, into MyTraceLight
// metadata.
const (
	// FieldRequest holds an *http.Request.
	FieldRequest = "request"
	// FieldUser holds a User or *User value.
	FieldUser = "user"
	// FieldTransaction holds a transaction ID as a string.
	FieldTransaction = "transaction"
	// FieldFingerprint holds a string slice ([]string), used to dictate the
	// grouping of this event.
	FieldFingerprint = "fingerprint"

	// These fields are simply omitted, as they are duplicated by the MyTraceLight SDK.
	FieldGoVersion = "go_version"
	FieldMaxProcs  = "go_maxprocs"

	// Name of the logger used by the MyTraceLight SDK.
	logger = "zerolog"
)

type Config struct {
	mytracelight.ClientOptions
	Options
}

type Options struct {
	// Levels specifies the log levels that will trigger event sending to MyTraceLight.
	// Only log messages at these levels will be sent. By default, the levels are
	// Error, Fatal, and Panic.
	Levels []zerolog.Level

	// WithBreadcrumbs, when enabled, adds log entries as breadcrumbs in MyTraceLight.
	// Breadcrumbs provide a trail of events leading up to an error, which can
	// be invaluable for understanding the context of issues.
	WithBreadcrumbs bool

	// FlushTimeout sets the maximum duration allowed for flushing events to MyTraceLight.
	// This is the time limit within which all pending events must be sent to MyTraceLight
	// before the application exits. A typical use is ensuring all logs are sent before
	// application shutdown. The default timeout is usually 3 seconds.
	FlushTimeout time.Duration
}

func (o *Options) SetDefaults() {
	if len(o.Levels) == 0 {
		o.Levels = []zerolog.Level{
			zerolog.ErrorLevel,
			zerolog.FatalLevel,
			zerolog.PanicLevel,
		}
	}

	if o.FlushTimeout == 0 {
		o.FlushTimeout = 3 * time.Second
	}
}

// New creates writer with provided DSN and options.
func New(cfg Config) (*Writer, error) {
	client, err := mytracelight.NewClient(cfg.ClientOptions)
	if err != nil {
		return nil, err
	}

	client.SetSDKIdentifier(sdkIdentifier)

	cfg.SetDefaults()

	levels := make(map[zerolog.Level]struct{}, len(cfg.Levels))
	for _, lvl := range cfg.Levels {
		levels[lvl] = struct{}{}
	}

	return &Writer{
		hub:             mytracelight.NewHub(client, mytracelight.NewScope()),
		levels:          levels,
		flushTimeout:    cfg.FlushTimeout,
		withBreadcrumbs: cfg.WithBreadcrumbs,
	}, nil
}

// NewWithHub creates a writer using an existing mytracelight Hub and options.
func NewWithHub(hub *mytracelight.Hub, opts Options) (*Writer, error) {
	if hub == nil {
		return nil, errors.New("hub cannot be nil")
	}

	opts.SetDefaults()

	levels := make(map[zerolog.Level]struct{}, len(opts.Levels))
	for _, lvl := range opts.Levels {
		levels[lvl] = struct{}{}
	}

	return &Writer{
		hub:             hub,
		levels:          levels,
		flushTimeout:    opts.FlushTimeout,
		withBreadcrumbs: opts.WithBreadcrumbs,
	}, nil
}

// Writer is a mytracelight events writer with std io.Writer interface.
type Writer struct {
	hub             *mytracelight.Hub
	levels          map[zerolog.Level]struct{}
	flushTimeout    time.Duration
	withBreadcrumbs bool
}

// addBreadcrumb adds event as a breadcrumb.
func (w *Writer) addBreadcrumb(event *mytracelight.Event) {
	if !w.withBreadcrumbs {
		return
	}

	breadcrumbType := "default"
	switch event.Level {
	case mytracelight.LevelFatal, mytracelight.LevelError:
		breadcrumbType = "error"
	}

	category := event.Tags["category"]

	data := make(map[string]interface{}, len(event.Tags))
	for k, v := range event.Tags {
		data[k] = v
	}

	w.hub.AddBreadcrumb(&mytracelight.Breadcrumb{
		Type:     breadcrumbType,
		Category: category,
		Message:  event.Message,
		Level:    event.Level,
		Data:     data,
	}, nil)
}

// Write handles zerolog's json and sends events to mytracelight.
func (w *Writer) Write(data []byte) (int, error) {
	n := len(data)

	lvl, err := parseLogLevel(data)
	if err != nil {
		return n, nil
	}

	event, ok := parseLogEvent(data)
	if !ok {
		return n, nil
	}

	event.Level, ok = levelsMapping[lvl]
	if !ok {
		return n, nil
	}

	if _, enabled := w.levels[lvl]; !enabled {
		// if the level is not enabled, add event as a breadcrumb
		w.addBreadcrumb(event)
		return n, nil
	}

	w.hub.CaptureEvent(event)
	// should flush before os.Exit
	if event.Level == mytracelight.LevelFatal {
		w.hub.Flush(w.flushTimeout)
	}

	return n, nil
}

func (w *Writer) WriteLevel(level zerolog.Level, p []byte) (int, error) {
	n := len(p)

	event, ok := parseLogEvent(p)
	if !ok {
		return n, nil
	}

	event.Level, ok = levelsMapping[level]
	if !ok {
		return n, nil
	}

	if _, enabled := w.levels[level]; !enabled {
		// if the level is not enabled, add event as a breadcrumb
		w.addBreadcrumb(event)
		return n, nil
	}

	w.hub.CaptureEvent(event)
	// should flush before os.Exit
	if event.Level == mytracelight.LevelFatal {
		w.hub.Flush(w.flushTimeout)
	}

	return n, nil
}

// Close forces client to flush all pending events.
// Can be useful before application exits.
func (w *Writer) Close() error {
	if ok := w.hub.Flush(w.flushTimeout); !ok {
		return ErrFlushTimeout
	}
	return nil
}

func parseLogLevel(data []byte) (zerolog.Level, error) {
	level, err := jsonparser.GetUnsafeString(data, zerolog.LevelFieldName)
	if err != nil {
		return zerolog.Disabled, nil
	}

	return zerolog.ParseLevel(level)
}

func parseLogEvent(data []byte) (*mytracelight.Event, bool) {
	event := mytracelight.NewEvent()
	event.Timestamp = now()
	event.Logger = logger

	err := jsonparser.ObjectEach(data, func(key, value []byte, dataType jsonparser.ValueType, _ int) error {
		k := string(key)
		switch k {
		case zerolog.MessageFieldName:
			event.Message = stringValue(value, dataType)
		case zerolog.ErrorFieldName:
			event.Exception = append(event.Exception, mytracelight.Exception{
				Value:      stringValue(value, dataType),
				Stacktrace: mytracelight.NewStacktrace(),
			})
		case zerolog.LevelFieldName, zerolog.TimestampFieldName:
		case FieldUser:
			var user mytracelight.User
			err := json.Unmarshal(value, &user)
			if err != nil {
				event.Tags[k] = string(value)
			} else {
				event.User = user
			}
		case FieldTransaction:
			event.Transaction = stringValue(value, dataType)
		case FieldFingerprint:
			var fp []string
			err := json.Unmarshal(value, &fp)
			if err != nil {
				event.Tags[k] = string(value)
			} else {
				event.Fingerprint = fp
			}
		case FieldGoVersion, FieldMaxProcs:
		default:
			event.Tags[k] = stringValue(value, dataType)
		}
		return nil
	})
	return event, err == nil
}

// stringValue returns the unescaped contents of a JSON string value.
// jsonparser.ObjectEach hands over string values still escaped, so without
// this quotes, backslashes and newlines reach MyTraceLight as \", \\ and \n.
func stringValue(value []byte, dataType jsonparser.ValueType) string {
	if dataType == jsonparser.String {
		if s, err := jsonparser.ParseString(value); err == nil {
			return s
		}
	}
	return string(value)
}
