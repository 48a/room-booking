package config

import (
	"testing"
	"time"
)

func TestLoadAppliesDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://booking:booking@db:5432/booking?sslmode=disable")

	c, err := Load()
	if err != nil {
		t.Fatalf("Load returned %v", err)
	}
	if c.Port != "8080" {
		t.Fatalf("port = %q, want the default 8080", c.Port)
	}
	if c.Database.MaxConnections != defaultMaxConnections {
		t.Fatalf("max connections = %d, want %d", c.Database.MaxConnections, defaultMaxConnections)
	}
	if c.Database.QueryTimeout != defaultQueryTimeout {
		t.Fatalf("query timeout = %s, want %s", c.Database.QueryTimeout, defaultQueryTimeout)
	}
	if c.Database.ConnectTimeout != defaultConnectTimeout {
		t.Fatalf("connect timeout = %s, want %s", c.Database.ConnectTimeout, defaultConnectTimeout)
	}
}

func TestLoadReadsOverrides(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://booking:booking@db:5432/booking?sslmode=disable")
	t.Setenv("APP_PORT", "9090")
	t.Setenv("DB_MAX_CONNECTIONS", "25")
	t.Setenv("DB_CONNECT_TIMEOUT", "3s")
	t.Setenv("DB_QUERY_TIMEOUT", "1500ms")

	c, err := Load()
	if err != nil {
		t.Fatalf("Load returned %v", err)
	}
	if c.Port != "9090" {
		t.Fatalf("port = %q, want 9090", c.Port)
	}
	if c.Database.MaxConnections != 25 {
		t.Fatalf("max connections = %d, want 25", c.Database.MaxConnections)
	}
	if c.Database.ConnectTimeout != 3*time.Second {
		t.Fatalf("connect timeout = %s, want 3s", c.Database.ConnectTimeout)
	}
	if c.Database.QueryTimeout != 1500*time.Millisecond {
		t.Fatalf("query timeout = %s, want 1.5s", c.Database.QueryTimeout)
	}
}

func TestLoadRejectsBadInput(t *testing.T) {
	cases := []struct {
		name  string
		env   map[string]string
		unset bool
	}{
		{name: "missing database url", unset: true},
		{name: "max connections is not a number", env: map[string]string{"DB_MAX_CONNECTIONS": "many"}},
		{name: "max connections is zero", env: map[string]string{"DB_MAX_CONNECTIONS": "0"}},
		{name: "query timeout is not a duration", env: map[string]string{"DB_QUERY_TIMEOUT": "soon"}},
		{name: "query timeout is negative", env: map[string]string{"DB_QUERY_TIMEOUT": "-1s"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if testCase.unset {
				t.Setenv("DATABASE_URL", "")
				t.Setenv("APP_PORT", "")
				t.Setenv("DB_MAX_CONNECTIONS", "")
				t.Setenv("DB_CONNECT_TIMEOUT", "")
				t.Setenv("DB_QUERY_TIMEOUT", "")
			} else {
				t.Setenv("DATABASE_URL", "postgres://booking:booking@db:5432/booking?sslmode=disable")
			}
			for name, value := range testCase.env {
				t.Setenv(name, value)
			}

			if _, err := Load(); err == nil {
				t.Fatal("Load accepted the configuration, want an error")
			}
		})
	}
}
