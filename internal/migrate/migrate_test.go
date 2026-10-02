package migrate

import "testing"

func TestPGXURLRewritesTheScheme(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "keeps credentials, host and options",
			in:   "postgres://booking:secret@db:5432/booking?sslmode=disable",
			want: "pgx5://booking:secret@db:5432/booking?sslmode=disable",
		},
		{
			name: "handles a url without credentials",
			in:   "postgres://localhost:5432/booking",
			want: "pgx5://localhost:5432/booking",
		},
		{
			name: "handles an already rewritten url",
			in:   "pgx5://db:5432/booking",
			want: "pgx5://db:5432/booking",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got, err := pgxURL(testCase.in)
			if err != nil {
				t.Fatalf("pgxURL returned %v", err)
			}
			if got != testCase.want {
				t.Fatalf("url = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestPGXURLReportsInvalidInput(t *testing.T) {
	t.Parallel()

	if _, err := pgxURL("://not a url"); err == nil {
		t.Fatal("pgxURL accepted a malformed url, want an error")
	}
}
