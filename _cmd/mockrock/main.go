package main

import (
	"flag"

	"github.com/secondarykey/mockrock"
	"github.com/secondarykey/mockrock/config"
)

var server string
var port int

func init() {
	flag.StringVar(&server, "s", "localhost", "Server Address")
	flag.IntVar(&port, "p", 8080, "Port")
}

func main() {

	flag.Parse()
	args := flag.Args()
	dir := ""
	if len(args) > 1 {
		dir = args[0]
	}

	err := mockrock.Listen(
		config.Server(server),
		config.Port(port),
		config.Dir(dir),
	)

	if err != nil {
		panic(err)
	}
}
