package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
)

func prettyPrint(v interface{}) string {
	pp, _ := json.MarshalIndent(v, "", "  ")
	return string(pp)
}

func fooErr() {
	barErr()
}

func barErr() {
	bazErr()
}

func bazErr() {
	panic(errors.New("sorry with error :("))
}

func fooMsg() {
	barMsg()
}

func barMsg() {
	bazMsg()
}

func bazMsg() {
	panic("sorry with message :(")
}

func main() {
	_ = mytracelight.Init(mytracelight.ClientOptions{
		Debug:            true,
		Dsn:              "https://hello@example.com/1337",
		AttachStacktrace: true,
		BeforeSend: func(e *mytracelight.Event, h *mytracelight.EventHint) *mytracelight.Event {
			fmt.Println(prettyPrint(e))
			return e
		},
	})

	mytracelight.ConfigureScope(func(scope *mytracelight.Scope) {
		scope.SetTag("oristhis", "justfantasy")
		scope.SetTag("isthis", "reallife")
		scope.SetLevel(mytracelight.LevelFatal)
		scope.SetUser(mytracelight.User{
			ID: "1337",
		})
	})

	func() {
		defer mytracelight.Recover()
		fooErr()
	}()

	func() {
		defer mytracelight.Recover()
		fooMsg()
	}()

	mytracelight.Flush(time.Second * 5)
}
