package config

type Config struct {
	Server string
	Port   int
	Dir    string
}

var gConf Config

func init() {
	gConf.Server = "localhost"
	gConf.Port = 8080
	gConf.Dir = ""
}

func Set(opts []Option) error {
	for _, opt := range opts {
		err := opt(&gConf)
		if err != nil {
			return err
		}
	}
	return nil
}

func Get() Config {
	return gConf
}
