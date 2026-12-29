// This is an example program that demonstrates an advanced use of the MyTraceLight
// SDK using Hub, Scope and EventProcessor to recover from runtime panics,
// report to MyTraceLight filtering specific frames from the stack trace and then
// letting the program crash as usual.
//
// Try it by running:
//
//	go run main.go
//
// To actually report events to MyTraceLight, set the DSN either by editing the
// appropriate line below or setting the environment variable MYTRACELIGHT_DSN to
// match the DSN of your MyTraceLight project.
package main

import (
	"fmt"
	"log"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
)

func main() {
	err := mytracelight.Init(mytracelight.ClientOptions{
		// Either set your DSN here or set the MYTRACELIGHT_DSN environment variable.
		Dsn: "",
		// Enable printing of SDK debug messages.
		// Useful when getting started or trying to figure something out.
		Debug: true,
		// This is an optional function with access to the event before it is
		// sent to MyTraceLight. The event can be mutated, or sending can be aborted
		// by returning nil.
		BeforeSend: func(event *mytracelight.Event, hint *mytracelight.EventHint) *mytracelight.Event { return event },
	})
	if err != nil {
		log.Fatalf("mytracelight.Init: %s", err)
	}
	// Flush buffered events before the program terminates.
	// Set the timeout to the maximum duration the program can afford to wait.
	defer mytracelight.Flush(2 * time.Second)

	rand.Seed(time.Now().UnixNano())

	nWorkers := 8
	var wg sync.WaitGroup

	// Run some worker goroutines to simulate work.
	for i := 0; i < nWorkers; i++ {
		wg.Add(1)
		go func() {
			// Note that wg.Done() must be outside of RecoverRepanic, otherwise
			// it would unblock wg.Wait() before RecoverRepanic is done doing
			// its job (reporting panic to MyTraceLight).
			defer wg.Done()
			RecoverRepanic(func() {
				// Sleep to simulate some work.
				//#nosec G404 -- We are fine using transparent, non-secure value here.
				time.Sleep(time.Duration(rand.Intn(1000)) * time.Millisecond)
				// Intentionally access an index out of bounds to trigger a runtime
				// panic.
				fmt.Println(make([]int, 3)[3])
			})
		}()
	}

	wg.Wait()
}

// RecoverRepanic calls f and, in case of a runtime panic, reports the panic to
// MyTraceLight and repanics.
//
// Note that if RecoverRepanic is called from multiple goroutines and they panic
// concurrently, then the repanic initiated from RecoverRepanic, unless handled
// further down the call stack, will cause the program to crash without waiting
// for other goroutines to finish their work. That means that most likely only
// the first panic will be successfully reported to MyTraceLight.
func RecoverRepanic(f func()) {
	// Clone the current hub so that modifications of the scope are visible only
	// within this function.
	hub := mytracelight.CurrentHub().Clone()

	// filterFrames removes frames from outgoing events that reference the
	// RecoverRepanic function and its subfunctions.
	filterFrames := func(event *mytracelight.Event) {
		for _, e := range event.Exception {
			if e.Stacktrace == nil {
				continue
			}
			frames := e.Stacktrace.Frames[:0]
			for _, frame := range e.Stacktrace.Frames {
				if frame.Module == "main" && strings.HasPrefix(frame.Function, "RecoverRepanic") {
					continue
				}
				frames = append(frames, frame)
			}
			e.Stacktrace.Frames = frames
		}
	}

	// Add an EventProcessor to the scope. The event processor is a function
	// that can change events before they are sent to MyTraceLight.
	// Alternatively, see also ClientOptions.BeforeSend, which is a special
	// event processor applied to error events.
	hub.ConfigureScope(func(scope *mytracelight.Scope) {
		scope.AddEventProcessor(func(event *mytracelight.Event, hint *mytracelight.EventHint) *mytracelight.Event {
			filterFrames(event)
			return event
		})
	})

	// See https://golang.org/ref/spec#Handling_panics.
	// This will recover from runtime panics and then panic again after
	// reporting to MyTraceLight.
	defer func() {
		if x := recover(); x != nil {
			// Create an event and enqueue it for reporting.
			hub.Recover(x)
			// Because the goroutine running this code is going to crash the
			// program, call Flush to send the event to MyTraceLight before it is too
			// late. Set the timeout to an appropriate value depending on your
			// program. The value is the maximum time to wait before giving up
			// and dropping the event.
			hub.Flush(2 * time.Second)
			// Note that if multiple goroutines panic, possibly only the first
			// one to call Flush will succeed in sending the event. If you want
			// to capture multiple panics and still crash the program
			// afterwards, you need to coordinate error reporting and
			// termination differently.
			panic(x)
		}
	}()

	// Run the original function.
	f()
}
