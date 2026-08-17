package db

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSplitStatements(t *testing.T) {
	tests := map[string]struct {
		input string
		want  []string
	}{
		"single statement without trailing semicolon": {
			input: "CREATE TABLE a (id INT)",
			want:  []string{"CREATE TABLE a (id INT)"},
		},
		"two statements": {
			input: "CREATE TABLE a (id INT);\nCREATE TABLE b (id INT);",
			want:  []string{"CREATE TABLE a (id INT)", "CREATE TABLE b (id INT)"},
		},
		"comments are stripped": {
			input: "-- leading note\nCREATE TABLE a (id INT); -- trailing note\nCREATE INDEX i ON a (id);",
			want:  []string{"CREATE TABLE a (id INT)", "CREATE INDEX i ON a (id)"},
		},
		"semicolon inside a string literal is not a separator": {
			input: "INSERT INTO a (name) VALUES ('one; two');",
			want:  []string{"INSERT INTO a (name) VALUES ('one; two')"},
		},
		"escaped quote inside a string literal": {
			input: "INSERT INTO a (name) VALUES ('it''s; fine');\nSELECT 1;",
			want:  []string{"INSERT INTO a (name) VALUES ('it''s; fine')", "SELECT 1"},
		},
		"double dash inside a string literal is not a comment": {
			input: "INSERT INTO a (name) VALUES ('a--b');",
			want:  []string{"INSERT INTO a (name) VALUES ('a--b')"},
		},
		"blank input": {
			input: "\n\n-- nothing but a comment\n",
			want:  nil,
		},
		"empty statements are dropped": {
			input: "SELECT 1;;;\n;SELECT 2;",
			want:  []string{"SELECT 1", "SELECT 2"},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, splitStatements(tc.input))
		})
	}
}

// TestEmbeddedMigrationsSplitCleanly guards the real migration files: each
// statement must be a complete command, since they are executed one by one.
func TestEmbeddedMigrationsSplitCleanly(t *testing.T) {
	entries, err := migrationFS.ReadDir("migrations")
	require.NoError(t, err)
	require.NotEmpty(t, entries)

	for _, entry := range entries {
		t.Run(entry.Name(), func(t *testing.T) {
			contents, err := migrationFS.ReadFile("migrations/" + entry.Name())
			require.NoError(t, err)

			statements := splitStatements(string(contents))
			require.NotEmpty(t, statements)

			for _, statement := range statements {
				assert.NotContains(t, statement, ";", "a split statement must not contain a separator")
				assert.False(t, strings.HasPrefix(statement, "--"), "comments must not survive as statements")
				// Every statement in this project is DDL or a seed insert.
				upper := strings.ToUpper(statement)
				assert.True(t,
					strings.HasPrefix(upper, "CREATE") || strings.HasPrefix(upper, "INSERT"),
					"unexpected statement: %s", firstLine(statement))
			}
		})
	}
}
