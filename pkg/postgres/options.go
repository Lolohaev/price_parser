package postgres

import (
	"time"

	"price_parser/pkg/logger"
)

// Option -.
type Option func(*Postgres)

// MaxPoolSize -.
func MaxPoolSize(size int) Option {
	return func(c *Postgres) {
		c.maxPoolSize = size
	}
}

// ConnAttempts -.
func ConnAttempts(attempts int) Option {
	return func(c *Postgres) {
		c.connAttempts = attempts
	}
}

// ConnTimeout -.
func ConnTimeout(timeout time.Duration) Option {
	return func(c *Postgres) {
		c.connTimeout = timeout
	}
}

// Logger задаёт логгер для сообщений при повторных попытках подключения.
func Logger(l logger.Interface) Option {
	return func(c *Postgres) {
		c.log = l
	}
}
