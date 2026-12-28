package data

import "testing"

func TestRedactSQL(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  string
	}{
		{
			name:  "string literal",
			query: "INSERT INTO posts (title, content) VALUES ('hello', 'secret body')",
			want:  "INSERT INTO posts (title, content) VALUES ('?', '?')",
		},
		{
			name:  "escaped quote",
			query: "SELECT * FROM posts WHERE title = 'it''s fine' AND id = 1",
			want:  "SELECT * FROM posts WHERE title = '?' AND id = 1",
		},
		{
			name:  "no literals",
			query: "SELECT count(*) FROM posts WHERE status = ?",
			want:  "SELECT count(*) FROM posts WHERE status = ?",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := redactSQL(tt.query); got != tt.want {
				t.Fatalf("redactSQL(%q) = %q, want %q", tt.query, got, tt.want)
			}
		})
	}
}
