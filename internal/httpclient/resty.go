package httpclient

import (
	"time"

	"price_parser/config"

	"github.com/go-resty/resty/v2"
)

// NewResty возвращает resty-клиент с ретраями. Прокси задаётся только если proxy_url в конфиге непустой.
func NewResty(cfg *config.Config) *resty.Client {
	c := resty.New()
	c.SetTimeout(cfg.Timeout())
	if cfg.ProxyURL != "" {
		c.SetProxy(cfg.ProxyURL)
	}

	c.SetRetryCount(cfg.Retry.Count).
		SetRetryWaitTime(time.Duration(cfg.Retry.WaitSeconds) * time.Second).
		SetRetryMaxWaitTime(time.Duration(cfg.Retry.MaxWaitSeconds) * time.Second)

	c.AddRetryCondition(func(r *resty.Response, err error) bool {
		if err != nil {
			return true
		}
		code := r.StatusCode()
		return code == 429 || code >= 500
	})

	return c
}
