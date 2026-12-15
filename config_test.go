package main

import (
	"flag"
	"strings"
	"testing"
	"time"
)

func configureForTest(env map[string]string, args ...string) (*server, string, string, error) {
	s := &server{}
	addr, dir, err := s.configure(flag.NewFlagSet("modeldock", flag.ContinueOnError), args, func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	})
	return s, addr, dir, err
}

func TestConfigurationDefaults(t *testing.T) {
	for _, env := range []map[string]string{nil, {
		"MODELDOCK_LISTEN": "", "MODELDOCK_PORT": "", "MODELDOCK_DATA": "", "MODELDOCK_CHECK_INTERVAL": "", "MODELDOCK_PUBLIC_API": "",
	}} {
		s, addr, dir, err := configureForTest(env)
		if err != nil || addr != "127.0.0.1:8787" || dir != "models" || s.interval != 24*time.Hour || s.public ||
			s.ollama != "http://127.0.0.1:11434" || s.strata != "" {
			t.Fatalf("unexpected defaults: %q %q %v %t %q %q %v", addr, dir, s.interval, s.public, s.ollama, s.strata, err)
		}
	}
}

func TestEnvironmentAndFlagPrecedence(t *testing.T) {
	env := map[string]string{
		"MODELDOCK_LISTEN": "0.0.0.0", "MODELDOCK_PORT": "9000", "MODELDOCK_DATA": "/data with spaces",
		"MODELDOCK_PUBLIC_API": "true", "MODELDOCK_CHECK_INTERVAL": "30m",
		"OLLAMA_URL": "", "STRATA_URL": "http://strata:8080/",
	}
	s, addr, dir, err := configureForTest(env)
	if err != nil || addr != "0.0.0.0:9000" || dir != "/data with spaces" || !s.public || s.interval != 30*time.Minute ||
		s.ollama != "" || s.strata != "http://strata:8080" {
		t.Fatalf("unexpected environment settings: %q %q %v %t %q %q %v", addr, dir, s.interval, s.public, s.ollama, s.strata, err)
	}
	env["MODELDOCK_CHECK_INTERVAL"] = "invalid"
	s, addr, dir, err = configureForTest(env, "-listen=:9001", "-data=here", "-public-api=false", "-check-interval=0", "-ollama=http://ollama:11434/", "-strata=")
	if err != nil || addr != ":9001" || dir != "here" || s.public || s.interval != 0 ||
		s.ollama != "http://ollama:11434" || s.strata != "" {
		t.Fatalf("unexpected CLI settings: %q %q %v %t %q %q %v", addr, dir, s.interval, s.public, s.ollama, s.strata, err)
	}
}

func TestListenAddressAndPort(t *testing.T) {
	for _, tc := range []struct {
		host, port string
		args       []string
		want       string
	}{
		{"", "9000", nil, "127.0.0.1:9000"},
		{"0.0.0.0", "", nil, "0.0.0.0:8787"},
		{"::1", "9001", nil, "[::1]:9001"},
		{"[::]", "8080", nil, "[::]:8080"},
		{"localhost", "9000", []string{"-listen=127.0.0.1"}, "127.0.0.1:9000"},
		{"0.0.0.0", "9000", []string{"-port=9001"}, "0.0.0.0:9001"},
		{"0.0.0.0:7777", "8787", nil, "0.0.0.0:7777"},
		{"[::1]:7777", "", []string{"-port=9002"}, "[::1]:9002"},
	} {
		env := map[string]string{"MODELDOCK_LISTEN": tc.host, "MODELDOCK_PORT": tc.port}
		_, addr, _, err := configureForTest(env, tc.args...)
		if err != nil || addr != tc.want {
			t.Errorf("expected %s, got %q (%v)", tc.want, addr, err)
		}
	}
}

func TestInvalidEnvironment(t *testing.T) {
	for _, tc := range []struct{ key, value string }{
		{"MODELDOCK_PORT", "http"},
		{"MODELDOCK_PORT", "0"},
		{"MODELDOCK_PORT", "65536"},
		{"MODELDOCK_LISTEN", "[::1"},
		{"MODELDOCK_PUBLIC_API", "maybe"},
		{"MODELDOCK_CHECK_INTERVAL", "tomorrow"},
		{"MODELDOCK_CHECK_INTERVAL", "-1s"},
		{"OLLAMA_URL", "invalid"},
		{"STRATA_URL", "ftp://example.org"},
	} {
		_, _, _, err := configureForTest(map[string]string{tc.key: tc.value})
		if err == nil || !strings.Contains(err.Error(), tc.key) {
			t.Errorf("expected error naming %s, got %v", tc.key, err)
		}
	}
}
