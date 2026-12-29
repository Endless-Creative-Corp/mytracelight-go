package main

import (
	"fmt"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
)

func runTask(monitorSlug string, duration time.Duration, shouldFail bool) {
	checkinId := mytracelight.CaptureCheckIn(
		&mytracelight.CheckIn{
			MonitorSlug: monitorSlug,
			Status:      mytracelight.CheckInStatusInProgress,
		},
		&mytracelight.MonitorConfig{
			Schedule:      mytracelight.CrontabSchedule("* * * * *"),
			MaxRuntime:    2,
			CheckInMargin: 1,
		},
	)
	task := fmt.Sprintf("Task[monitor_slug=%s,id=%s]", monitorSlug, *checkinId)
	fmt.Printf("Task started: %s\n", task)

	time.Sleep(duration)

	var status mytracelight.CheckInStatus
	if shouldFail {
		status = mytracelight.CheckInStatusError
	} else {
		status = mytracelight.CheckInStatusOK
	}

	mytracelight.CaptureCheckIn(
		&mytracelight.CheckIn{
			ID:          *checkinId,
			MonitorSlug: monitorSlug,
			Status:      status,
		},
		nil,
	)
	fmt.Printf("Task finished: %s; Status: %s\n", task, status)
}

// runMonitoredTask does the same as runTask using mytracelight.WithMonitor, which
// sends the in_progress and final check-ins around the job and creates or
// updates the monitor from the given config.
func runMonitoredTask(monitorSlug string, duration time.Duration) {
	err := mytracelight.WithMonitor(monitorSlug, &mytracelight.MonitorConfig{
		Schedule:      mytracelight.CrontabSchedule("* * * * *"),
		MaxRuntime:    2,
		CheckInMargin: 1,
	}, func() error {
		time.Sleep(duration)
		return nil
	})
	fmt.Printf("Task finished: monitor_slug=%s; err=%v\n", monitorSlug, err)
}

func main() {
	_ = mytracelight.Init(mytracelight.ClientOptions{
		Dsn:   "",
		Debug: true,
	})

	// Start a task that runs every minute and always succeeds
	go func() {
		for {
			go runTask("mytracelight-go-periodic-task-success", time.Second, false)
			time.Sleep(time.Minute)
		}
	}()

	time.Sleep(3 * time.Second)

	// Start a task that runs every minute and fails every second time
	go func() {
		shouldFail := true
		for {
			go runTask("mytracelight-go-periodic-task-sometimes-fail", 2*time.Second, shouldFail)
			time.Sleep(time.Minute)
			shouldFail = !shouldFail
		}
	}()

	time.Sleep(3 * time.Second)

	// Start a task that runs every minute, wrapped with mytracelight.WithMonitor
	go func() {
		for {
			go runMonitoredTask("mytracelight-go-periodic-task-with-monitor", time.Second)
			time.Sleep(time.Minute)
		}
	}()

	select {}
}
