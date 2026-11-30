package content

import "encoding/json"

// contentSnapshot captures the editor-visible state of a content at a version so
// rollback can restore more than title/body (metadata, visibility, taxonomy, …).
type contentSnapshot struct {
	Title          string  `json:"title"`
	Slug           string  `json:"slug"`
	Type           string  `json:"type"`
	ContentKind    string  `json:"content_kind"`
	Excerpt        *string `json:"excerpt"`
	CoverImageURL  *string `json:"cover_image_url"`
	RenderMode     string  `json:"render_mode"`
	Language       string  `json:"language"`
	Visibility     string  `json:"visibility"`
	Layout         string  `json:"layout"`
	AccessPolicy   *string `json:"access_policy"`
	PricingRule    *string `json:"pricing_rule"`
	SinglePrice    *int64  `json:"single_price"`
	SingleCurrency string  `json:"single_currency"`
	SEOMeta        *string `json:"seo_meta"`
	MetaJSON       *string `json:"meta_json"`
	Status         string  `json:"status"`
	BlockFilePath  *string `json:"block_file_path"`
	ContentHash    *string `json:"content_hash"`
	CategoryIDs    []uint  `json:"category_ids"`
	TagIDs         []uint  `json:"tag_ids"`
}

func makeSnapshot(c *Content, catIDs, tagIDs []uint) *string {
	if c == nil {
		return nil
	}
	normalize := func(in []uint) []uint {
		if in == nil {
			return []uint{}
		}
		return in
	}
	snap := contentSnapshot{
		Title:          c.Title,
		Slug:           c.Slug,
		Type:           c.Type,
		ContentKind:    c.ContentKind,
		Excerpt:        c.Excerpt,
		CoverImageURL:  c.CoverImageURL,
		RenderMode:     c.RenderMode,
		Language:       c.Language,
		Visibility:     c.Visibility,
		Layout:         c.Layout,
		AccessPolicy:   c.AccessPolicy,
		PricingRule:    c.PricingRule,
		SinglePrice:    c.SinglePrice,
		SingleCurrency: c.SingleCurrency,
		SEOMeta:        c.SEOMeta,
		MetaJSON:       c.MetaJSON,
		Status:         c.Status,
		BlockFilePath:  c.BlockFilePath,
		ContentHash:    c.ContentHash,
		CategoryIDs:    normalize(catIDs),
		TagIDs:         normalize(tagIDs),
	}
	b, err := json.Marshal(snap)
	if err != nil {
		return nil
	}
	v := string(b)
	return &v
}

func applySnapshot(c *Content, snap *contentSnapshot) {
	if c == nil || snap == nil {
		return
	}
	c.Title = snap.Title
	c.Slug = snap.Slug
	c.Type = snap.Type
	c.ContentKind = snap.ContentKind
	c.Excerpt = snap.Excerpt
	c.CoverImageURL = snap.CoverImageURL
	c.RenderMode = snap.RenderMode
	c.Language = snap.Language
	c.Visibility = snap.Visibility
	c.Layout = snap.Layout
	c.AccessPolicy = snap.AccessPolicy
	c.PricingRule = snap.PricingRule
	c.SinglePrice = snap.SinglePrice
	c.SingleCurrency = snap.SingleCurrency
	c.SEOMeta = snap.SEOMeta
	c.MetaJSON = snap.MetaJSON
	c.BlockFilePath = snap.BlockFilePath
	c.ContentHash = snap.ContentHash
}
