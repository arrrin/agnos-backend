package repository

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// escapeLike guards against a caller turning a search term into a wildcard, so
// it is worth pinning down even though the surrounding query needs a database.
func TestEscapeLike(t *testing.T) {
	tests := map[string]string{
		"somchai":  "somchai",
		"50%":      `50\%`,
		"a_b":      `a\_b`,
		`back\sla`: `back\\sla`,
		"%_%":      `\%\_\%`,
	}

	for input, want := range tests {
		t.Run(input, func(t *testing.T) {
			assert.Equal(t, want, escapeLike(input))
		})
	}
}
