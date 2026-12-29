package main

import (
	"github.com/Endless-Creative-Corp/mytracelight-go"
	mytracelightzerolog "github.com/Endless-Creative-Corp/mytracelight-go/zerolog"
	"github.com/rs/zerolog"
	"os"
	"time"
)

func main() {
	w, err := mytracelightzerolog.New(mytracelightzerolog.Config{
		Options: mytracelightzerolog.Options{
			Levels: []zerolog.Level{
				zerolog.DebugLevel,
				zerolog.ErrorLevel,
				zerolog.FatalLevel,
				zerolog.PanicLevel,
			},
			WithBreadcrumbs: true,
			FlushTimeout:    5 * time.Second,
		},
		ClientOptions: mytracelight.ClientOptions{
			Dsn:              "",
			Environment:      "development",
			Release:          "1.0",
			Debug:            true,
			AttachStacktrace: true,
		},
	})

	if err != nil {
		panic(err)
	}

	defer func() {
		err = w.Close()
		if err != nil {
			panic(err)
		}
	}()

	m := zerolog.MultiLevelWriter(os.Stdout, w)
	logger := zerolog.New(m).With().Timestamp().Logger()

	logger.Debug().Msg("Application has started")
	logger.Error().Msg("Oh no!")
	logger.Fatal().Msg("Can't continue...")
}
