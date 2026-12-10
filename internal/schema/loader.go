package schema

import (
	"context"
	"fmt"
	"os"
	"time"
)

// Loader abstracts where the document comes from so tests can inject it.
type Loader func(ctx context.Context) (*Document, error)

// FixtureLoader reads a recorded document, waiting delay first to emulate a
// slow API server.
func FixtureLoader(path string, delay time.Duration) Loader {
	return func(ctx context.Context) (*Document, error) {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		data, err := os.ReadFile(path) //nolint:gosec // developer-supplied fixture path
		if err != nil {
			return nil, fmt.Errorf("reading fixture: %w", err)
		}
		return Parse(data)
	}
}
