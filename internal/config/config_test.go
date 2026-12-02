package config

import (
	"strings"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	const (
		databaseURL = "postgres://user:pass@localhost:5432/wozniak?sslmode=disable"
		token       = "0123456789abcdef0123456789abcdef"
	)

	tests := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr []string
	}{
		{
			name: "all settings",
			env: map[string]string{
				envDatabaseURL: databaseURL,
				envToken:       token,
				envListenAddr:  "127.0.0.1:9090",
				envJobsFile:    "/srv/wozniak/jobs.yaml",
			},
			want: Config{
				DatabaseURL: databaseURL,
				Token:       token,
				ListenAddr:  "127.0.0.1:9090",
				JobsFile:    "/srv/wozniak/jobs.yaml",
			},
		},
		{
			name: "defaults",
			env: map[string]string{
				envDatabaseURL: databaseURL,
				envToken:       token,
			},
			want: Config{
				DatabaseURL: databaseURL,
				Token:       token,
				ListenAddr:  defaultListenAddr,
				JobsFile:    defaultJobsFile,
			},
		},
		{
			name: "missing database url",
			env: map[string]string{
				envToken: token,
			},
			wantErr: []string{envDatabaseURL},
		},
		{
			name: "missing token",
			env: map[string]string{
				envDatabaseURL: databaseURL,
			},
			wantErr: []string{envToken},
		},
		{
			name: "short token",
			env: map[string]string{
				envDatabaseURL: databaseURL,
				envToken:       strings.Repeat("a", minTokenLength-1),
			},
			wantErr: []string{envToken},
		},
		{
			name: "listen address without port",
			env: map[string]string{
				envDatabaseURL: databaseURL,
				envToken:       token,
				envListenAddr:  "8080",
			},
			wantErr: []string{envListenAddr},
		},
		{
			name: "listen address with non-numeric port",
			env: map[string]string{
				envDatabaseURL: databaseURL,
				envToken:       token,
				envListenAddr:  ":http",
			},
			wantErr: []string{envListenAddr},
		},
		{
			name: "every problem",
			env: map[string]string{
				envListenAddr: "8080",
			},
			wantErr: []string{envDatabaseURL, envToken, envListenAddr},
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
				for _, name := range tt.wantErr {
					if !strings.Contains(err.Error(), name) {
						t.Errorf("LoadConfig() error = %q, want it to mention %s", err, name)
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
			if got.Token != tt.want.Token {
				t.Errorf("Token = %q, want %q", got.Token, tt.want.Token)
			}
			if got.ListenAddr != tt.want.ListenAddr {
				t.Errorf("ListenAddr = %q, want %q", got.ListenAddr, tt.want.ListenAddr)
			}
			if got.JobsFile != tt.want.JobsFile {
				t.Errorf("JobsFile = %q, want %q", got.JobsFile, tt.want.JobsFile)
			}
		})
	}
}

func setEnv(t *testing.T, env map[string]string) {
	t.Helper()

	for _, name := range []string{envDatabaseURL, envToken, envListenAddr, envJobsFile} {
		t.Setenv(name, env[name])
	}
}
