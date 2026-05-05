package fetch

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"price_parser/config"
	"price_parser/internal/model"

	"github.com/go-resty/resty/v2"
	"github.com/tidwall/gjson"
)

// ProductRow — одна позиция из JSON-массива `products` (остальные поля ответа игнорируются).

const productsJSONPath = "products"

func Run(ctx context.Context, cfg *config.Config, client *resty.Client) error {
	base, err := url.Parse(cfg.APIBase)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return fmt.Errorf("invalid api_base URL")
	}

	outPath := cfg.Output.Path
	if dir := filepath.Dir(outPath); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("mkdir output: %w", err)
		}
	}

	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create output file: %w", err)
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false)

	method := strings.ToUpper(strings.TrimSpace(cfg.CatalogRequest.Method))
	if method == "" {
		method = http.MethodGet
	}

	vars := map[string]string{}
	for k, v := range cfg.Substitutions {
		vars[k] = v
	}

	for _, cat := range cfg.Categories {
		vars["CATEGORY_ID"] = cat.ID
		vars["CATEGORY_NAME"] = cat.Name

		body, err := getItems(ctx, cfg, client, base, method, vars, cat.ID, cat.Name)
		if err != nil {
			return err
		}

		items := gjson.GetBytes(body, productsJSONPath)
		if !items.Exists() {
			return fmt.Errorf("category %q: %q not found in response (preview=%s)",
				cat.Name, productsJSONPath, preview(body, 600))
		}

		count := 0
		var encErr error
		if items.IsArray() {
			items.ForEach(func(_, el gjson.Result) bool {
				row := model.ProductRow{
					CategoryID:    cat.ID,
					CategoryName:  cat.Name,
					ID:            el.Get("id").String(),
					Available:     el.Get("available").String(),
					Name:          el.Get("name").String(),
					Price:         el.Get("price").String(),
					OriginalPrice: el.Get("original_price").String(),
					Discount:      el.Get("discount").String(),
					CanonicalURL:  el.Get("canonical_url").String(),
				}
				if err := enc.Encode(row); err != nil {
					encErr = err
					return false
				}
				count++
				return true
			})
		} else {
			return fmt.Errorf("category %q: %q must be a JSON array", cat.Name, productsJSONPath)
		}

		if encErr != nil {
			return fmt.Errorf("category %q: write JSON: %w", cat.Name, encErr)
		}

		if count == 0 {
			return fmt.Errorf("category %q: empty products array", cat.Name)
		}
	}

	return nil
}

func getItems(ctx context.Context, cfg *config.Config, client *resty.Client, base *url.URL, method string, vars map[string]string, categoryID, categoryName string) ([]byte, error) {
	u, err := buildURL(base, cfg, vars)
	if err != nil {
		return nil, err
	}

	r := client.R().
		SetContext(ctx).
		SetHeader("User-Agent", cfg.UserAgent).
		SetHeader("Accept", "application/json, text/plain, */*")

	for k, v := range cfg.ExtraHeaders {
		if v != "" {
			r.SetHeader(k, v)
		}
	}

	var resp *resty.Response
	bt := strings.TrimSpace(cfg.CatalogRequest.BodyTemplate)
	switch method {
	case http.MethodPost:
		if bt != "" {
			ct := strings.TrimSpace(cfg.CatalogRequest.ContentType)
			if ct == "" {
				ct = "application/json"
			}
			r.SetHeader("Content-Type", ct)
			r.SetBody(substAll(bt, vars))
		}
		resp, err = r.Post(u.String())
	default:
		resp, err = r.Get(u.String())
	}

	if err != nil {
		return nil, fmt.Errorf("category %q (%s): request: %w", categoryName, categoryID, err)
	}

	body := resp.Body()
	status := resp.StatusCode()
	if !resp.IsSuccess() {
		return nil, fmt.Errorf("category %q (%s): HTTP %d, body_preview=%s",
			categoryName, categoryID, status, preview(body, 400))
	}
	return body, nil
}

func getShops(ctx context.Context, client *resty.Client, q, lat, lon string) ([]byte, error) {
	rawURL := "https://kuper.ru/api/v3/multisearches"
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid shops API URL: %w", err)
	}

	params := u.Query()
	params.Add("include[]", "retailer")
	params.Add("include[]", "closest_shipping_options")
	params.Add("verticals[]", "all")
	params.Add("q", q)
	params.Add("lat", lat)
	params.Add("lon", lon)
	u.RawQuery = params.Encode()

	r := client.R().
		SetContext(ctx).
		SetHeader("User-Agent", "price_parser"). // Use a distinct User-Agent
		SetHeader("Accept", "application/json, text/plain, */*")

	resp, err := r.Get(u.String())
	if err != nil {
		return nil, fmt.Errorf("shops request: %w", err)
	}

	body := resp.Body()
	status := resp.StatusCode()
	if !resp.IsSuccess() {
		return nil, fmt.Errorf("shops: HTTP %d, body_preview=%s",
			status, preview(body, 400))
	}

	return body, nil
}

func buildURL(base *url.URL, cfg *config.Config, vars map[string]string) (*url.URL, error) {
	relPath := strings.Trim(substAll(cfg.CatalogRequest.Path, vars), "/")
	var segments []string
	for _, s := range strings.Split(relPath, "/") {
		if s != "" {
			segments = append(segments, s)
		}
	}
	u := base.JoinPath(segments...)

	q := url.Values{}
	for k, v := range cfg.GlobalQuery {
		if v != "" {
			q.Set(k, substAll(v, vars))
		}
	}
	for k, v := range cfg.CatalogRequest.Query {
		if v != "" {
			q.Set(k, substAll(v, vars))
		}
	}
	u.RawQuery = q.Encode()

	return u, nil
}

func substAll(s string, vars map[string]string) string {
	out := s
	for k, v := range vars {
		out = strings.ReplaceAll(out, "{{"+k+"}}", v)
	}
	return out
}

func preview(b []byte, n int) string {
	s := strings.ReplaceAll(string(b), "\n", " ")
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
