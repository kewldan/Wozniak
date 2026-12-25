package config

import (
	"strings"
	"testing"
	"time"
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
				envAgentToken:  token + "-agent",
				envAgentPoll:   "5s",
			},
			want: Config{
				DatabaseURL: databaseURL,
				Token:       token,
				ListenAddr:  "127.0.0.1:9090",
				JobsFile:    "/srv/wozniak/jobs.yaml",
				AgentToken:  token + "-agent",
				AgentPoll:   5 * time.Second,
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
				AgentPoll:   defaultAgentPoll,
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
			name: "short agent token",
			env: map[string]string{
				envDatabaseURL: databaseURL,
				envToken:       token,
				envAgentToken:  "short",
			},
			wantErr: []string{envAgentToken},
		},
		{
			name: "agent poll too often",
			env: map[string]string{
				envDatabaseURL: databaseURL,
				envToken:       token,
				envAgentPoll:   "100ms",
			},
			wantErr: []string{envAgentPoll},
		},
		{
			name: "agent poll not a duration",
			env: map[string]string{
				envDatabaseURL: databaseURL,
				envToken:       token,
				envAgentPoll:   "15",
			},
			wantErr: []string{envAgentPoll},
		},
		{
			name:    "token with a trailing space",
			env:     map[string]string{envDatabaseURL: databaseURL, envToken: token + " "},
			wantErr: []string{envToken, "spaces"},
		},
		{
			name:    "agent token with a carriage return",
			env:     map[string]string{envDatabaseURL: databaseURL, envToken: token, envAgentToken: token + "\r"},
			wantErr: []string{envAgentToken, "spaces"},
		},
		{
			name:    "example token",
			env:     map[string]string{envDatabaseURL: databaseURL, envToken: "change-me-to-a-random-32-byte-hex-value"},
			wantErr: []string{envToken, "example value"},
		},
		{
			name:    "example agent token",
			env:     map[string]string{envDatabaseURL: databaseURL, envToken: token, envAgentToken: "change-me-to-another-random-32-byte-hex-value"},
			wantErr: []string{envAgentToken, "example value"},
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
				for _, name := range []string{envToken, envAgentToken} {
					if value := strings.TrimSpace(tt.env[name]); value != "" && strings.Contains(err.Error(), value) {
						t.Errorf("LoadConfig() error contains the value of %s", name)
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
			if got.AgentToken != tt.want.AgentToken {
				t.Errorf("AgentToken = %q, want %q", got.AgentToken, tt.want.AgentToken)
			}
			if got.AgentPoll != tt.want.AgentPoll {
				t.Errorf("AgentPoll = %s, want %s", got.AgentPoll, tt.want.AgentPoll)
			}
		})
	}
}

func setEnv(t *testing.T, env map[string]string) {
	t.Helper()

	for _, name := range []string{envDatabaseURL, envToken, envListenAddr, envJobsFile, envAgentToken, envAgentPoll} {
		t.Setenv(name, env[name])
	}
}
