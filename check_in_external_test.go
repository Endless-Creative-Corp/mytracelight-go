package mytracelight_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/mytracelighttest"
)

func checkInEvents(t *testing.T, f *mytracelighttest.Fixture) []*mytracelight.Event {
	t.Helper()
	f.Flush()
	events := f.Events()
	for _, event := range events {
		require.Equal(t, "check_in", event.Type)
		require.NotNil(t, event.CheckIn)
	}
	return events
}

func TestHubWithMonitor(t *testing.T) {
	t.Parallel()

	errJob := errors.New("job failed")
	monitorConfig := &mytracelight.MonitorConfig{
		Schedule:      mytracelight.CrontabSchedule("0 3 * * *"),
		CheckInMargin: 5,
		MaxRuntime:    30,
		Timezone:      "UTC",
	}

	tests := []struct {
		name          string
		monitorConfig *mytracelight.MonitorConfig
		fnErr         error
		wantStatus    mytracelight.CheckInStatus
	}{
		{
			name:          "ok",
			monitorConfig: monitorConfig,
			wantStatus:    mytracelight.CheckInStatusOK,
		},
		{
			name:          "error",
			monitorConfig: monitorConfig,
			fnErr:         errJob,
			wantStatus:    mytracelight.CheckInStatusError,
		},
		{
			name:       "nil config",
			wantStatus: mytracelight.CheckInStatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mytracelighttest.Run(t, func(t *testing.T, f *mytracelighttest.Fixture) {
				calls := 0
				err := f.Hub.WithMonitor("my-job", tt.monitorConfig, func() error {
					calls++
					time.Sleep(3 * time.Second)
					return tt.fnErr
				})
				assert.Equal(t, 1, calls)
				assert.Equal(t, tt.fnErr, err)

				events := checkInEvents(t, f)
				require.Len(t, events, 2)

				start, end := events[0], events[1]
				assert.Equal(t, "my-job", start.CheckIn.MonitorSlug)
				assert.Equal(t, mytracelight.CheckInStatusInProgress, start.CheckIn.Status)
				assert.Zero(t, start.CheckIn.Duration)
				assert.Equal(t, tt.monitorConfig, start.MonitorConfig)

				assert.Equal(t, start.CheckIn.ID, end.CheckIn.ID)
				assert.Equal(t, "my-job", end.CheckIn.MonitorSlug)
				assert.Equal(t, tt.wantStatus, end.CheckIn.Status)
				assert.Equal(t, 3*time.Second, end.CheckIn.Duration)
				assert.Nil(t, end.MonitorConfig)
			})
		})
	}
}

func TestHubWithMonitorPanic(t *testing.T) {
	t.Parallel()
	mytracelighttest.Run(t, func(t *testing.T, f *mytracelighttest.Fixture) {
		assert.PanicsWithValue(t, "boom", func() {
			_ = f.Hub.WithMonitor("my-job", nil, func() error {
				time.Sleep(time.Second)
				panic("boom")
			})
		})

		events := checkInEvents(t, f)
		require.Len(t, events, 2)
		assert.Equal(t, mytracelight.CheckInStatusInProgress, events[0].CheckIn.Status)
		assert.Equal(t, events[0].CheckIn.ID, events[1].CheckIn.ID)
		assert.Equal(t, mytracelight.CheckInStatusError, events[1].CheckIn.Status)
		assert.Equal(t, time.Second, events[1].CheckIn.Duration)
	})
}

func TestWithMonitor(t *testing.T) {
	f := mytracelighttest.NewFixture(t, mytracelighttest.WithGlobal())

	monitorConfig := &mytracelight.MonitorConfig{Schedule: mytracelight.IntervalSchedule(1, mytracelight.MonitorScheduleUnitHour)}
	err := mytracelight.WithMonitor("my-job", monitorConfig, func() error { return nil })
	require.NoError(t, err)

	events := checkInEvents(t, f)
	require.Len(t, events, 2)
	assert.Equal(t, monitorConfig, events[0].MonitorConfig)
	assert.Equal(t, mytracelight.CheckInStatusOK, events[1].CheckIn.Status)
}
