package template

// NewEngine creates an Engine of the given type.
// Currently only "go" is supported. The engineType parameter is kept for
// forward-compatibility but always returns a GoEngine.
func NewEngine(engineType string) Engine {
	return NewGoEngine()
}
