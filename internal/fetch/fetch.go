package fetch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"price_parser/config"
	"price_parser/internal/model"
	"price_parser/pkg/logger"

	"github.com/go-resty/resty/v2"
	"github.com/tidwall/gjson"
)

// ProductRow — одна позиция из JSON-массива `products` (остальные поля ответа игнорируются).

const (
	productsJSONPath   = "products"
	metaJSONPath       = "meta"
	totalPagesJSONPath = "total_pages"

	productsPage      = 1
	maxProductPages   = 100
	selectedShopIndex = 2
)

func Run(ctx context.Context, cfg *config.Config, client *resty.Client, log logger.Interface) error {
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

	shopsMethod := strings.ToUpper(strings.TrimSpace(cfg.ShopsRequest.Method))
	if shopsMethod == "" {
		shopsMethod = http.MethodGet
	}
	itemsMethod := strings.ToUpper(strings.TrimSpace(cfg.CatalogRequest.Method))
	if itemsMethod == "" {
		itemsMethod = http.MethodGet
	}

	vars := map[string]string{}
	for k, v := range cfg.Substitutions {
		vars[k] = v
	}
	vars["LAT"] = strconv.FormatFloat(cfg.Address.Lat, 'f', 6, 64)
	vars["LON"] = strconv.FormatFloat(cfg.Address.Lon, 'f', 6, 64)

	for _, cat := range cfg.Categories {
		vars["CATEGORY_ID"] = cat.ID
		vars["CATEGORY_NAME"] = cat.Name

		shops, err := getShops(ctx, cfg, client, base, shopsMethod, vars, cat.ID, cat.Name, log)
		if err != nil {
			return err
		}
		log.Info("category %q (%s): shops found=%d", cat.Name, cat.ID, len(shops))

		if len(shops) == 0 {
			return errors.New("no shops found")
		}
		if selectedShopIndex >= len(shops) {
			return fmt.Errorf("category %q (%s): shop index %d is out of range, shops found=%d",
				cat.Name, cat.ID, selectedShopIndex, len(shops))
		}

		shop := shops[selectedShopIndex]
		vars["STORE_ID"] = strconv.Itoa(shop.StoreId)
		currentPage := productsPage
		maxPages := maxProductPages
		vars["PAGE"] = strconv.Itoa(currentPage)

		for i := 1; i <= maxPages; i++ {
			if i > maxPages {
				break
			}
			log.Info("category %q (%s): selected shop=%q store_id=%d page=%d",
				cat.Name, cat.ID, shop.Name, shop.StoreId, currentPage)

			body, err := getItems(ctx, cfg, client, base, itemsMethod, vars, cat.ID, cat.Name, log)
			if err != nil {
				return err
			}

			items := gjson.GetBytes(body, productsJSONPath)
			if !items.Exists() {
				return fmt.Errorf("category %q: %q not found in response (preview=%s)",
					cat.Name, productsJSONPath, preview(body, 600))
			}

			meta := gjson.GetBytes(body, metaJSONPath)
			if !meta.Exists() {
				return fmt.Errorf("category %q: metainfo not found in response (preview=%s)",
					cat.Name, metaJSONPath, preview(body, 600))
			}
			maxPagesFromResp, err := strconv.Atoi(meta.Path(totalPagesJSONPath))
			if err != nil {
				maxPages = 3
			} else {
				maxPages = maxPagesFromResp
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
			log.Info("category %q (%s): products written=%d", cat.Name, cat.ID, count)
		}
	}

	return nil
}

func getItems(ctx context.Context, cfg *config.Config, client *resty.Client, base *url.URL, method string, vars map[string]string, categoryID, categoryName string, log logger.Interface) ([]byte, error) {
	u, err := buildURL(base, cfg, cfg.CatalogRequest, vars)
	if err != nil {
		return nil, err
	}
	log.Debug("category %q (%s): products %s %s", categoryName, categoryID, method, u.String())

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

func getShops(ctx context.Context, cfg *config.Config, client *resty.Client, base *url.URL, method string, vars map[string]string, categoryID, categoryName string, log logger.Interface) ([]model.ShopInfo, error) {
	u, err := buildURL(base, cfg, cfg.ShopsRequest, vars)
	if err != nil {
		return nil, err
	}
	log.Debug("category %q (%s): shops %s %s", categoryName, categoryID, method, u.String())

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
	bt := strings.TrimSpace(cfg.ShopsRequest.BodyTemplate)
	switch method {
	case http.MethodPost:
		if bt != "" {
			ct := strings.TrimSpace(cfg.ShopsRequest.ContentType)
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
		return nil, fmt.Errorf("category %q (%s): shops request: %w", categoryName, categoryID, err)
	}

	body := resp.Body()
	status := resp.StatusCode()
	if !resp.IsSuccess() {
		return nil, fmt.Errorf("category %q (%s): shops HTTP %d, body_preview=%s",
			categoryName, categoryID, status, preview(body, 400))
	}

	var shops []model.ShopResponse
	if err := json.Unmarshal(body, &shops); err != nil {
		return nil, fmt.Errorf("category %q (%s): unmarshal shops response: %w", categoryName, categoryID, err)
	}

	var result []model.ShopInfo
	for _, shop := range shops {
		result = append(result, model.ShopInfo{
			Name:    shop.Retailer.Name,
			StoreId: shop.StoreId,
		})
	}

	return result, nil
}

func buildURL(base *url.URL, cfg *config.Config, req config.RequestConfig, vars map[string]string) (*url.URL, error) {
	relPath := strings.Trim(substAll(req.Path, vars), "/")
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
	for k, values := range req.Query {
		for _, v := range values {
			if v != "" {
				q.Add(k, substAll(v, vars))
			}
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
