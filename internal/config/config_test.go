package config

import (
	"slices"
	"strings"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	const (
		databaseURL = "postgres://user:pass@localhost:5432/wozniak?sslmode=disable"
		token       = "token-a"
	)

	tests := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr []string
	}{
		{
			name: "all settings set",
			env: map[string]string{
				envDatabaseURL:  databaseURL,
				envHTTPPort:     "9090",
				envIngestTokens: "token-a, token-b",
				envJobsFile:     "/etc/wozniak/jobs.yaml",
			},
			want: Config{
				DatabaseURL:  databaseURL,
				HTTPPort:     9090,
				IngestTokens: []string{"token-a", "token-b"},
				JobsFile:     "/etc/wozniak/jobs.yaml",
			},
		},
		{
			name: "optional settings default",
			env: map[string]string{
				envDatabaseURL:  databaseURL,
				envIngestTokens: token,
			},
			want: Config{
				DatabaseURL:  databaseURL,
				HTTPPort:     defaultHTTPPort,
				IngestTokens: []string{token},
				JobsFile:     defaultJobsFile,
			},
		},
		{
			name: "duplicate tokens are collapsed",
			env: map[string]string{
				envDatabaseURL:  databaseURL,
				envIngestTokens: "token-a,token-a, token-b",
			},
			want: Config{
				DatabaseURL:  databaseURL,
				HTTPPort:     defaultHTTPPort,
				IngestTokens: []string{"token-a", "token-b"},
				JobsFile:     defaultJobsFile,
			},
		},
		{
			name: "missing database url",
			env: map[string]string{
				envDatabaseURL:  "",
				envIngestTokens: token,
			},
			wantErr: []string{envDatabaseURL},
		},
		{
			name: "missing tokens",
			env: map[string]string{
				envDatabaseURL:  databaseURL,
				envIngestTokens: "   ",
			},
			wantErr: []string{envIngestTokens},
		},
		{
			name: "port is not a number",
			env: map[string]string{
				envDatabaseURL:  databaseURL,
				envIngestTokens: token,
				envHTTPPort:     "eight thousand",
			},
			wantErr: []string{envHTTPPort},
		},
		{
			name: "port out of range",
			env: map[string]string{
				envDatabaseURL:  databaseURL,
				envIngestTokens: token,
				envHTTPPort:     "65536",
			},
			wantErr: []string{envHTTPPort},
		},
		{
			name: "every problem is reported",
			env: map[string]string{
				envDatabaseURL:  "",
				envIngestTokens: "",
				envHTTPPort:     "0",
			},
			wantErr: []string{envDatabaseURL, envHTTPPort, envIngestTokens},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setEnv(t, tt.env)

			got, err := LoadConfig()

			if len(tt.wantErr) > 0 {
				if err == nil {
					t.Fatalf("LoadConfig() = %+v, want an error", got)
				}
				for _, variable := range tt.wantErr {
					if !strings.Contains(err.Error(), variable) {
						t.Errorf("LoadConfig() error = %q, want it to mention %s", err, variable)
					}
				}
				return
			}

			if err != nil {
				t.Fatalf("LoadConfig() error = %v", err)
			}

			if got.DatabaseURL != tt.want.DatabaseURL {
				t.Errorf("DatabaseURL = %q, want %q", got.DatabaseURL, tt.want.DatabaseURL)
			}
			if got.HTTPPort != tt.want.HTTPPort {
				t.Errorf("HTTPPort = %d, want %d", got.HTTPPort, tt.want.HTTPPort)
			}
			if !slices.Equal(got.IngestTokens, tt.want.IngestTokens) {
				t.Errorf("IngestTokens = %v, want %v", got.IngestTokens, tt.want.IngestTokens)
			}
			if got.JobsFile != tt.want.JobsFile {
				t.Errorf("JobsFile = %q, want %q", got.JobsFile, tt.want.JobsFile)
			}
		})
	}
}

func setEnv(t *testing.T, env map[string]string) {
	t.Helper()
	for _, variable := range []string{envDatabaseURL, envHTTPPort, envIngestTokens, envJobsFile} {
		t.Setenv(variable, env[variable])
	}
}