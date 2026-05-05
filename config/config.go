package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	LogLevel       string            `mapstructure:"log_level"`
	ProxyURL       string            `mapstructure:"proxy_url"`
	APIBase        string            `mapstructure:"api_base"`
	TimeoutSeconds int               `mapstructure:"timeout_seconds"`
	UserAgent      string            `mapstructure:"user_agent"`
	GlobalQuery    map[string]string `mapstructure:"global_query"`
	ExtraHeaders   map[string]string `mapstructure:"extra_headers"`
	Substitutions  map[string]string `mapstructure:"substitutions"`
	CatalogRequest RequestConfig     `mapstructure:"catalog_request"`
	ShopsRequest   RequestConfig     `mapstructure:"shops_request"`
	Response       ResponseExtract   `mapstructure:"response"`
	Categories     []Category        `mapstructure:"categories"`
	Output         OutputCfg         `mapstructure:"output"`
	Retry          RetryCfg          `mapstructure:"retry"`
	Address        Address           `mapstructure:"address"`
}

type Address struct {
	Lat float64 `mapstructure:"lat"`
	Lon float64 `mapstructure:"lon"`
}

type RetryCfg struct {
	Count          int `mapstructure:"count"`
	WaitSeconds    int `mapstructure:"wait_seconds"`
	MaxWaitSeconds int `mapstructure:"max_wait_seconds"`
}

type RequestConfig struct {
	Method       string              `mapstructure:"method"`
	Path         string              `mapstructure:"path"`
	Query        map[string][]string `mapstructure:"query"`
	BodyTemplate string              `mapstructure:"body_template"`
	ContentType  string              `mapstructure:"content_type"`
}

type ResponseExtract struct {
	ItemsPath string            `mapstructure:"items_path"`
	Fields    map[string]string `mapstructure:"fields"`
}

type Category struct {
	ID   string `mapstructure:"id"`
	Name string `mapstructure:"name"`
}

type OutputCfg struct {
	Path string `mapstructure:"path"`
}

// projectRoot — каталог с go.mod при обходе вверх от текущей рабочей директории; иначе cwd.
func projectRoot() string {
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	d := wd
	for {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
		parent := filepath.Dir(d)
		if parent == d {
			return wd
		}
		d = parent
	}
}

// NewConfig читает ./config.yaml в корне проекта (рядом с go.mod) через viper.
func NewConfig() (*Config, error) {
	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("json")
	v.AddConfigPath(projectRoot())

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshal: %w", err)
	}

	if strings.TrimSpace(cfg.LogLevel) == "" {
		cfg.LogLevel = "info"
	}
	if cfg.TimeoutSeconds <= 0 {
		cfg.TimeoutSeconds = 60
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "price-parser/1.0"
	}
	if cfg.Retry.Count <= 0 {
		cfg.Retry.Count = 3
	}
	if cfg.Retry.WaitSeconds <= 0 {
		cfg.Retry.WaitSeconds = 2
	}
	if cfg.Retry.MaxWaitSeconds <= 0 {
		cfg.Retry.MaxWaitSeconds = 15
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *Config) Validate() error {
	// в рамках ручного тестирования я отключил прокси
	//if c.ProxyURL == "" {
	//	return fmt.Errorf("proxy_url is required")
	//}
	//if pu, err := url.Parse(c.ProxyURL); err != nil || pu.Scheme == "" || pu.Host == "" {
	//	return fmt.Errorf("invalid proxy_url")
	//}
	if c.APIBase == "" {
		return fmt.Errorf("api_base is required")
	}
	if err := validateRequest("catalog_request", c.CatalogRequest); err != nil {
		return err
	}
	if err := validateRequest("shops_request", c.ShopsRequest); err != nil {
		return err
	}
	if len(c.Categories) == 0 {
		return fmt.Errorf("at least one category is required")
	}
	if c.Output.Path == "" {
		return fmt.Errorf("output.path is required")
	}
	return nil
}

func validateRequest(name string, req RequestConfig) error {
	if req.Path == "" {
		return fmt.Errorf("%s.path is required", name)
	}
	m := strings.ToUpper(strings.TrimSpace(httpMethodOrDefault(req.Method)))
	if m != "GET" && m != "POST" {
		return fmt.Errorf("%s.method must be GET or POST", name)
	}
	body := strings.TrimSpace(req.BodyTemplate)
	if body != "" && m == "GET" {
		return fmt.Errorf("%s.body_template cannot be used with GET; switch method to POST", name)
	}
	return nil
}

func (c *Config) Timeout() time.Duration {
	return time.Duration(c.TimeoutSeconds) * time.Second
}

func httpMethodOrDefault(m string) string {
	if m == "" {
		return "GET"
	}
	return m
}
