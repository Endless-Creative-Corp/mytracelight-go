package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
)

func prettyPrint(v interface{}) string {
	pp, _ := json.MarshalIndent(v, "", "  ")
	return string(pp)
}

type devNullTransport struct{}

func (t *devNullTransport) Configure(options mytracelight.ClientOptions) {
	dsn, _ := mytracelight.NewDsn(options.Dsn)
	fmt.Println()
	fmt.Println("Store Endpoint:", dsn.StoreAPIURL())
	fmt.Println("Headers:", dsn.RequestHeaders())
	fmt.Println()
}
func (t *devNullTransport) SendEvent(event *mytracelight.Event) {
	fmt.Println("Faked Transport")
}

func (t *devNullTransport) Flush(timeout time.Duration) bool {
	return true
}

func recoverHandler() {
	defer mytracelight.Recover()
	panic("ups")
}

func beforeSend() {
	mytracelight.CaptureMessage("Drop me!")
}

func captureMessage() {
	mytracelight.CaptureMessage("say what again. SAY WHAT again")
}

func configureScope() {
	mytracelight.ConfigureScope(func(scope *mytracelight.Scope) {
		scope.SetTag("oristhis", "justfantasy")
		scope.SetTag("isthis", "reallife")
		scope.SetLevel(mytracelight.LevelFatal)
		scope.SetUser(mytracelight.User{
			ID: "1337",
		})
	})
}

func withScope() {
	mytracelight.WithScope(func(scope *mytracelight.Scope) {
		scope.SetLevel(mytracelight.LevelFatal)
		mytracelight.CaptureException(errors.New("say what again. SAY WHAT again"))
	})
}

func addBreadcrumbs() {
	mytracelight.AddBreadcrumb(&mytracelight.Breadcrumb{
		Message: "Random breadcrumb 1",
	})

	mytracelight.AddBreadcrumb(&mytracelight.Breadcrumb{
		Message: "Random breadcrumb 2",
	})

	mytracelight.AddBreadcrumb(&mytracelight.Breadcrumb{
		Message: "Random breadcrumb 3",
	})
}

func withScopeAndConfigureScope() {
	mytracelight.WithScope(func(scope *mytracelight.Scope) {
		mytracelight.ConfigureScope(func(scope *mytracelight.Scope) {
			scope.SetTags(map[string]string{
				"istillcant": "42",
				"believe":    "that",
			})
			scope.SetTags(map[string]string{
				"italready": "works",
				"just":      "likethat",
			})
		})

		event := mytracelight.NewEvent()
		event.Message = "say what again. SAY WHAT again"
		mytracelight.CaptureEvent(event)
	})
}

type CustomComplexError struct {
	Message      string
	AnswerToLife int
}

func (e CustomComplexError) Error() string {
	return "CustomComplexError: " + e.Message
}

func (e CustomComplexError) GimmeMoreData() string {
	return strconv.Itoa(e.AnswerToLife)
}

func eventHint() {
	mytracelight.CaptureException(CustomComplexError{Message: "Captured", AnswerToLife: 42})
}

func main() {
	if err := mytracelight.Init(mytracelight.ClientOptions{
		Debug:        true,
		Dsn:          "https://hello@example.com/1337",
		IgnoreErrors: []string{"^(?i)drop me"},
		BeforeSend: func(event *mytracelight.Event, hint *mytracelight.EventHint) *mytracelight.Event {
			if ex, ok := hint.OriginalException.(CustomComplexError); ok {
				event.Message = event.Message + " - " + ex.GimmeMoreData()
			}

			fmt.Printf("%s\n\n", prettyPrint(event))

			return event
		},
		BeforeBreadcrumb: func(breadcrumb *mytracelight.Breadcrumb, _ *mytracelight.BreadcrumbHint) *mytracelight.Breadcrumb {
			if breadcrumb.Message == "Random breadcrumb 3" {
				breadcrumb.Message = "Not so random breadcrumb 3"
			}

			fmt.Printf("%s\n\n", prettyPrint(breadcrumb))

			return breadcrumb
		},
		SampleRate: 1,
		Transport:  &devNullTransport{},
		Integrations: func(integrations []mytracelight.Integration) []mytracelight.Integration {
			return append(integrations, integrations[1])
		},
	}); err != nil {
		panic(err)
	}

	beforeSend()
	configureScope()
	withScope()
	captureMessage()
	addBreadcrumbs()
	withScopeAndConfigureScope()
	recoverHandler()
	eventHint()
}
