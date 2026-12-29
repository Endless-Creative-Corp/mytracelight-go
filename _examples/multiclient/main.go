package main

import (
	"fmt"
	"log"

	"github.com/Endless-Creative-Corp/mytracelight-go"
)

type pickleIntegration struct{}

func (pi *pickleIntegration) Name() string {
	return "PickleIntegration"
}

func (pi *pickleIntegration) SetupOnce(client *mytracelight.Client) {
	client.AddEventProcessor(pi.processor)
}

func (pi *pickleIntegration) processor(event *mytracelight.Event, hint *mytracelight.EventHint) *mytracelight.Event {
	event.Message = fmt.Sprintf("PickleRick Says: %s", event.Message)
	return event
}

func main() {
	scope1 := mytracelight.NewScope()
	client1, _ := mytracelight.NewClient(mytracelight.ClientOptions{
		Dsn: "https://hello@example.com/1",
		BeforeSend: func(event *mytracelight.Event, hint *mytracelight.EventHint) *mytracelight.Event {
			log.Println(event.Message)
			return nil
		},
		Integrations: func(integrations []mytracelight.Integration) []mytracelight.Integration {
			return append(integrations, &pickleIntegration{})
		},
	})
	hub1 := mytracelight.NewHub(client1, scope1)

	scope2 := mytracelight.NewScope()
	client2, _ := mytracelight.NewClient(mytracelight.ClientOptions{
		Dsn: "https://hello@example.com/2",
		BeforeSend: func(event *mytracelight.Event, hint *mytracelight.EventHint) *mytracelight.Event {
			log.Println(event.Message)
			return nil
		},
	})
	hub2 := mytracelight.NewHub(client2, scope2)

	hub1.CaptureMessage("Hub: altered message by pickleIntegration")
	hub2.CaptureMessage("Hub: _NOT_ altered message by pickleIntegration")

	client1.CaptureMessage("Client: altered message by pickleIntegration", &mytracelight.EventHint{}, scope1)
	client2.CaptureMessage("Client: _NOT_ altered message by pickleIntegration", &mytracelight.EventHint{}, scope2)
}
