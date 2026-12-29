package main

import (
	"log"
	"time"

	"github.com/Endless-Creative-Corp/mytracelight-go"
)

func main() {
	mytracelightSyncTransport := mytracelight.NewHTTPSyncTransport()
	mytracelightSyncTransport.Timeout = time.Second * 3

	_ = mytracelight.Init(mytracelight.ClientOptions{
		Dsn:       "https://hello@example.com/1337",
		Debug:     true,
		Transport: mytracelightSyncTransport,
	})

	go func() {
		mytracelight.CaptureMessage("Event #1")
		log.Println(1)
		mytracelight.CaptureMessage("Event #2")
		log.Println(2)
	}()

	mytracelight.CaptureMessage("Event #3")
	log.Println(3)
	mytracelight.CaptureMessage("Event #4")
	log.Println(4)
	mytracelight.CaptureMessage("Event #5")
	log.Println(5)

	go func() {
		mytracelight.CaptureMessage("Event #6")
		log.Println(6)
		mytracelight.CaptureMessage("Event #7")
		log.Println(7)
	}()
}
