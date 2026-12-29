package main

import (
	"fmt"
	"net/http"

	mytracelightnegroni "github.com/Endless-Creative-Corp/mytracelight-go/negroni"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/urfave/negroni/v3"
)

func main() {
	_ = mytracelight.Init(mytracelight.ClientOptions{
		Dsn: "",
		BeforeSend: func(event *mytracelight.Event, hint *mytracelight.EventHint) *mytracelight.Event {
			if hint.Context != nil {
				if req, ok := hint.Context.Value(mytracelight.RequestContextKey).(*http.Request); ok {
					// You have access to the original Request
					fmt.Println(req)
				}
			}
			fmt.Println(event)
			return event
		},
		Debug:            true,
		AttachStacktrace: true,
	})

	app := negroni.Classic()

	app.Use(mytracelightnegroni.New(mytracelightnegroni.Options{
		Repanic: true,
	}))

	app.Use(negroni.HandlerFunc(func(rw http.ResponseWriter, r *http.Request, next http.HandlerFunc) {
		hub := mytracelight.GetHubFromContext(r.Context())
		hub.Scope().SetTag("someRandomTag", "maybeYouNeedIt")
		next(rw, r)
	}))

	mux := http.NewServeMux()

	mux.HandleFunc("/", func(rw http.ResponseWriter, r *http.Request) {
		hub := mytracelight.GetHubFromContext(r.Context())
		hub.WithScope(func(scope *mytracelight.Scope) {
			scope.SetTag("unwantedQuery", "someQueryDataMaybe")
			hub.CaptureMessage("User provided unwanted query string, but we recovered just fine")
		})
		rw.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("/foo", func(rw http.ResponseWriter, r *http.Request) {
		// mytracelightnagroni handler will catch it just fine, and because we attached "someRandomTag"
		// in the middleware before, it will be sent through as well
		panic("y tho")
	})

	app.UseHandler(mux)

	_ = http.ListenAndServe(":3000", app)
}
