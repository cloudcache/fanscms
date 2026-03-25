package template

// NewEngine creates an Engine of the given type.
// Supported types: "go" (default), "handlebars" / "ghost".
func NewEngine(engineType string) Engine {
	switch engineType {
	case "handlebars", "ghost":
		return NewHandlebarsEngine()
	default:
		return NewGoEngine()
	}
}
