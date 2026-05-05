package model

type ProductRow struct {
	CategoryID   string `json:"category_id"`
	CategoryName string `json:"category_name"`

	// field from kuper.ru response
	ID            string `json:"id"`
	Available     string `json:"available"`
	Name          string `json:"name"`
	Price         string `json:"price"`
	OriginalPrice string `json:"original_price"`
	Discount      string `json:"discount"`
	CanonicalURL  string `json:"canonical_url"`
}
