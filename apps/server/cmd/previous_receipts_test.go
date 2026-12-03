package cmd

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseBackfillArgs(t *testing.T) {
	cases := []struct {
		name      string
		args      []string
		providers []string
		since     time.Time
		wantErr   bool
	}{
		{name: "no args means everything"},
		{name: "providers are lowercased", args: []string{"EPS", "mts"}, providers: []string{"eps", "mts"}},
		{name: "since as separate arg", args: []string{"eps", "--since", "03/2024"}, providers: []string{"eps"}, since: time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)},
		{name: "since with equals", args: []string{"--since=3-2024"}, since: time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)},
		{name: "since without value", args: []string{"--since"}, wantErr: true},
		{name: "bad since", args: []string{"--since", "13/2024"}, wantErr: true},
		{name: "unknown flag", args: []string{"--all"}, wantErr: true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert := require.New(t)

			// Act
			got, err := parseBackfillArgs(c.args)

			// Assert
			if c.wantErr {
				assert.Error(err)
				return
			}
			assert.NoError(err)
			assert.Equal(c.providers, got.providers)
			assert.True(c.since.Equal(got.since), "since = %v, want %v", got.since, c.since)
		})
	}
}
