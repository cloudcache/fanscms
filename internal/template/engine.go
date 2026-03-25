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
}
