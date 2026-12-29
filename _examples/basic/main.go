// This is an example program that makes an HTTP request and prints response
// headers. Whenever a request fails, the error is reported to MyTraceLight.
//
// Try it by running:
//
//	go run main.go
//	go run main.go https://mytracelight.my.id
//	go run main.go bad-url
//
// To actually report events to MyTraceLight, set the DSN either by editing the
// appropriate line below or setting the environment variable MYTRACELIGHT_DSN to
// match the DSN of your MyTraceLight project.
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
)

// release is the release of this program that will be reported to MyTraceLight.
// Use go build -ldflags='-X main.release=VALUE' to set this value in build
// time.
// If not set, a default release value will be derived in runtime from
// environment variables or the Git repository in the current working directory.
var release string

func main() {
	if len(os.Args) < 2 {
		log.Fatalf("usage: %s URL", os.Args[0])
	}

	err := mytracelight.Init(mytracelight.ClientOptions{
		// Either set your DSN here or set the MYTRACELIGHT_DSN environment variable.
		Dsn: "",
		// Enable printing of SDK debug messages.
		// Useful when getting started or trying to figure something out.
		Debug:   true,
		Release: release,
	})
	if err != nil {
		log.Fatalf("mytracelight.Init: %s", err)
	}
	// Flush buffered events before the program terminates.
	// Set the timeout to the maximum duration the program can afford to wait.
	defer mytracelight.Flush(2 * time.Second)

	resp, err := http.Get(os.Args[1])
	if err != nil {
		mytracelight.CaptureException(err)
		log.Printf("reported to MyTraceLight: %s", err)
		return
	}
	defer resp.Body.Close()

	for header, values := range resp.Header {
		for _, value := range values {
			fmt.Printf("%s=%s\n", header, value)
		}
	}
}
