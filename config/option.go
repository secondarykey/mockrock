package config

type Option func(*Config) error

func Server(v string) Option {
	return func(c *Config) error {
		c.Server = v
		return nil
	}
}

func Port(v int) Option {
	return func(c *Config) error {
		c.Port = v
		return nil
	}
}

func Dir(v string) Option {
	return func(c *Config) error {
		c.Dir = v
		return nil
	}
}
