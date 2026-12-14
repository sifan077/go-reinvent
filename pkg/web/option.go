package web

import "time"

// config 保存 HTTP Server 的配置参数。
type config struct {
	readTimeout  time.Duration
	writeTimeout time.Duration
	idleTimeout  time.Duration
}

// Option 是 Web 引擎的函数选项。
type Option func(*config)

// WithReadTimeout 设置读取请求的最大时长（0 表示不限制）。
func WithReadTimeout(d time.Duration) Option {
	return func(c *config) {
		c.readTimeout = d
	}
}

// WithWriteTimeout 设置写响应的最大时长（0 表示不限制）。
func WithWriteTimeout(d time.Duration) Option {
	return func(c *config) {
		c.writeTimeout = d
	}
}

// WithIdleTimeout 设置保持连接空闲的最大时长（0 表示不限制）。
func WithIdleTimeout(d time.Duration) Option {
	return func(c *config) {
		c.idleTimeout = d
	}
}

// applyOptions 应用选项并返回配置（默认全部为 0，即不限制）。
func applyOptions(opts []Option) config {
	var cfg config
	for _, opt := range opts {
		opt(&cfg)
	}
	return cfg
}
