package mockrock

import (
	"fmt"
	"net/http"
	"os"

	"github.com/secondarykey/mockrock/config"
	"github.com/secondarykey/mockrock/console"
	"github.com/secondarykey/mockrock/handler"
)

func Transcription(dir string, opts ...config.Option) error {
	return console.Start(dir, os.Stdout)
}

func Listen(opts ...config.Option) error {

	err := config.Set(opts)
	if err != nil {
		return err
	}

	err = handler.Register()
	if err != nil {
		return err
	}

	conf := config.Get()
	serve := fmt.Sprintf("%s:%d", conf.Server, conf.Port)
	fmt.Printf("Listen[%s]\n", serve)
	http.ListenAndServe(serve, nil)

	return nil
}

func Extract(opts ...config.Option) error {
	return nil
}
