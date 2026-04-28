package template

// Engine is the template rendering interface
type Engine interface {
	// LoadTheme loads all templates from a theme directory
	LoadTheme(themePath string) error
	// Render renders a template by name with the given context
	Render(templateName string, ctx interface{}) (string, error)
	// RenderString renders a template from a string
	RenderString(tmplStr string, ctx interface{}) (string, error)
	// HasTemplate checks if a template exists
	HasTemplate(name string) bool
	// RegisterFunc registers a custom template function
	RegisterFunc(name string, fn interface{})
	// FindLayoutBySuffix returns the first rawLayout key whose name ends with
	// the given suffix (e.g. "/single.html").  Used as a last-resort fallback
	// when explicit Hugo lookup candidates are all absent.  Returns "" if none
	// found.
	FindLayoutBySuffix(suffix string) string
}
