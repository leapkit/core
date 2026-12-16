package db

import "testing"

func TestParamsOption(t *testing.T) {
	t.Run("encodes key value pairs", func(t *testing.T) {
		cs := &connSettings{}
		Params("sslmode", "disable", "timezone", "UTC")(cs)

		if cs.params != "sslmode=disable&timezone=UTC" {
			t.Errorf("unexpected params: %q", cs.params)
		}
	})

	t.Run("keeps trailing key without a value", func(t *testing.T) {
		cs := &connSettings{}
		Params("sslmode", "disable", "orphan")(cs)

		if cs.params != "orphan=&sslmode=disable" {
			t.Errorf("unexpected params: %q", cs.params)
		}
	})

	t.Run("WithDriver sets the driver", func(t *testing.T) {
		cs := &connSettings{}
		WithDriver("sqlite")(cs)

		if cs.driver != "sqlite" {
			t.Errorf("expected sqlite driver, got %q", cs.driver)
		}
	})
}

func TestConnectionURL(t *testing.T) {
	tests := []struct {
		name   string
		cs     connSettings
		expect string
	}{
		{
			name:   "no params returns url unchanged",
			cs:     connSettings{url: "database.db"},
			expect: "database.db",
		},
		{
			name:   "appends params with question mark",
			cs:     connSettings{url: "database.db", params: "a=1"},
			expect: "database.db?a=1",
		},
		{
			name:   "appends params with ampersand when query exists",
			cs:     connSettings{url: "database.db?_fk=true", params: "a=1"},
			expect: "database.db?_fk=true&a=1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cs.connectionURL(); got != tt.expect {
				t.Errorf("expected %q, got %q", tt.expect, got)
			}
		})
	}
}
