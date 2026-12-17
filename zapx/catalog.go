package zapx

import (
	"context"
	"net/url"
)

// ProductVServer is the product slug of vServers in the order API (the
// product kind and token permissions are called "vserver").
const ProductVServer = "vps"

// CatalogService covers the discovery endpoints used to build orders.
type CatalogService struct{ c *Client }

// Products lists purchasable products. Requires orders.view.
func (s *CatalogService) Products(ctx context.Context) ([]Product, error) {
	var out struct {
		Products []Product `json:"products"`
	}
	if _, err := s.c.do(ctx, "GET", "/products", nil, &out); err != nil {
		return nil, err
	}
	return out.Products, nil
}

// Plans lists the plans of a product. gameSlug is only used for gameservers.
func (s *CatalogService) Plans(ctx context.Context, productSlug, gameSlug string) (*PlanCatalog, error) {
	var out struct {
		Catalog PlanCatalog `json:"catalog"`
	}
	var opts []requestOption
	if gameSlug != "" {
		opts = append(opts, withQuery(url.Values{"gameSlug": {gameSlug}}))
	}
	if _, err := s.c.do(ctx, "GET", "/products/"+pathEscape(productSlug)+"/plans", nil, &out, opts...); err != nil {
		return nil, err
	}
	return &out.Catalog, nil
}

// Regions lists the regions a product can be ordered in. With an empty
// productSlug it lists all active regions.
func (s *CatalogService) Regions(ctx context.Context, productSlug string) ([]Region, error) {
	var out struct {
		Regions []Region `json:"regions"`
	}
	path := "/regions"
	if productSlug != "" {
		path = "/products/" + pathEscape(productSlug) + "/regions"
	}
	if _, err := s.c.do(ctx, "GET", path, nil, &out); err != nil {
		return nil, err
	}
	return out.Regions, nil
}

// VServerTemplates lists the OS templates for ordering and reinstalling
// vServers. Requires vserver.reinstall.
func (s *CatalogService) VServerTemplates(ctx context.Context) ([]OSTemplate, error) {
	var out struct {
		Templates []OSTemplate `json:"templates"`
	}
	if _, err := s.c.do(ctx, "GET", "/vservers/reinstall-templates", nil, &out); err != nil {
		return nil, err
	}
	return out.Templates, nil
}
