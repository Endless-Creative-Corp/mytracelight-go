package mytracelight_test

import (
	"fmt"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/Endless-Creative-Corp/mytracelight-go/attribute"
)

func TestConcurrentScopeUsage(_ *testing.T) {
	var wg sync.WaitGroup

	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(x int) {
			defer wg.Done()
			mytracelight.WithScope(func(scope *mytracelight.Scope) {
				touchScope(scope, x)
			})
		}(i)
		wg.Add(1)
		go func(x int) {
			defer wg.Done()
			mytracelight.ConfigureScope(func(scope *mytracelight.Scope) {
				touchScope(scope, x)
			})
		}(i)
	}

	for i := 0; i < 10; i++ {
		func(x int) {
			mytracelight.WithScope(func(scope *mytracelight.Scope) {
				touchScope(scope, x)
			})
		}(i)

		func(x int) {
			mytracelight.ConfigureScope(func(scope *mytracelight.Scope) {
				touchScope(scope, x)
			})
		}(i)
	}

	// wait for goroutines to finish
	wg.Wait()
}

func touchScope(scope *mytracelight.Scope, x int) {
	scope.SetTag("foo", "bar")
	scope.SetContext("foo", mytracelight.Context{"foo": "bar"})
	scope.SetAttributes(attribute.String("foo", "bar"))
	scope.RemoveAttribute("foo")
	scope.SetLevel(mytracelight.LevelDebug)
	scope.SetFingerprint([]string{"foo"})
	scope.AddBreadcrumb(&mytracelight.Breadcrumb{Message: "foo"}, 100)
	scope.AddAttachment(&mytracelight.Attachment{Filename: "foo.txt"})
	scope.SetUser(mytracelight.User{ID: "foo"})
	scope.SetRequest(httptest.NewRequest("GET", "/foo", nil))
	scope.SetPropagationContext(mytracelight.NewPropagationContext())
	scope.SetSpan(&mytracelight.Span{TraceID: mytracelight.TraceIDFromHex("d49d9bf66f13450b81f65bc51cf49c03")})

	mytracelight.CaptureException(fmt.Errorf("error %d", x))

	scope.ClearBreadcrumbs()
	scope.Clone()
}
