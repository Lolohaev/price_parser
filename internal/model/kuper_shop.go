package model

type ShopInfo struct {
	Name    string `json:"name"`
	StoreId int    `json:"store_id"`
}

type ShopResponse struct {
	Retailer ShopInfo `json:"retailer"`
	StoreId  int      `json:"store_id"`
}
