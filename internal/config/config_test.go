package config

import (
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testHash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"

func setDevelopmentEnv(t *testing.T) {
	t.Helper()
	t.Setenv("APP_ENV", "development")
	t.Setenv("PERMITPAL_USERS", "driver:"+testHash)
	t.Setenv("SESSION_SECRET", strings.Repeat("s", 32))
	// Explicitly empty file settings disable the default secret paths.
	for _, key := range []string{
		"PERMITPAL_USERS_FILE", "SESSION_SECRET_FILE", "DATABASE_URL_FILE", "DATABASE_URL",
		"DATA_STORE", "SECURE_COOKIES", "METRICS_ADDR", "APP_TIMEZONE", "TRUSTED_PROXY_CIDRS",
		"LOG_LEVEL", "PORT", "SESSION_COOKIE",
	} {
		t.Setenv(key, "")
	}
}

func unsetEnv(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "") // Register restoration of the original value.
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
}

func mustLoad(t *testing.T) *Config {
	t.Helper()
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestLoadValidation(t *testing.T) {
	const shortSecret = "SESSION_SECRET must be at least 32 characters"
	const unknownEnv = "APP_ENV must be development or production"
	setDevelopmentEnv(t)
	for _, tt := range []struct {
		name, key, value, wantErr string
	}{
		{"missing users", "PERMITPAL_USERS", "", "PERMITPAL_USERS is required"},
		{"missing secret", "SESSION_SECRET", "", "SESSION_SECRET is required"},
		{"short secret", "SESSION_SECRET", "short", shortSecret},
		{"short multibyte secret", "SESSION_SECRET", strings.Repeat("😀", 8), shortSecret},
		{"invalid cookies", "SECURE_COOKIES", "sometimes", "SECURE_COOKIES must be a boolean value"},
		{"staging", "APP_ENV", "staging", unknownEnv},
		{"abbreviated production", "APP_ENV", "prod", unknownEnv},
		{"misspelled production", "APP_ENV", "producton", unknownEnv},
		{"abbreviated development", "APP_ENV", "dev", unknownEnv},
		{"invalid timezone", "APP_TIMEZONE", "Eastern", "APP_TIMEZONE"},
		{"invalid proxy", "TRUSTED_PROXY_CIDRS", "10.0.1.0/24,proxy", "TRUSTED_PROXY_CIDRS"},
		{"short mapped prefix", "TRUSTED_PROXY_CIDRS", "::ffff:0.0.0.0/95", "/96 or longer"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(tt.key, tt.value)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Load error = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadParsesSecureCookiesCaseInsensitively(t *testing.T) {
	setDevelopmentEnv(t)
	t.Setenv("DATA_STORE", "memory")
	for _, tt := range []struct {
		env, value string
		want       bool
	}{
		{"development", "TRUE", true},
		{"production", "FALSE", false},
	} {
		t.Run(tt.value, func(t *testing.T) {
			t.Setenv("APP_ENV", tt.env)
			t.Setenv("SECURE_COOKIES", tt.value)
			if got := mustLoad(t).SecureCookies; got != tt.want {
				t.Fatalf("SecureCookies = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestLoadProductionDefaults(t *testing.T) {
	setDevelopmentEnv(t)
	t.Setenv("APP_ENV", "Production")
	t.Setenv("DATABASE_URL", "postgres://localhost/permitpal")
	unsetEnv(t, "DATA_STORE")
	unsetEnv(t, "SECURE_COOKIES")

	cfg := mustLoad(t)
	if cfg.AppEnv != "production" {
		t.Fatalf("AppEnv = %q, want production", cfg.AppEnv)
	}
	if cfg.DataStore != DataStorePostgres {
		t.Fatalf("DataStore = %q, want postgres", cfg.DataStore)
	}
	if !cfg.SecureCookies {
		t.Fatal("SecureCookies = false, want true")
	}
}

func TestLoadNormalizesLogLevel(t *testing.T) {
	setDevelopmentEnv(t)
	t.Setenv("LOG_LEVEL", "WARN")
	if got := mustLoad(t).LogLevel; got != "warn" {
		t.Fatalf("LogLevel = %q, want warn", got)
	}
}

func TestLoadFailsForMissingExplicitSecretFile(t *testing.T) {
	setDevelopmentEnv(t)
	t.Setenv("SESSION_SECRET", "")
	t.Setenv("SESSION_SECRET_FILE", filepath.Join(t.TempDir(), "missing"))
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "SESSION_SECRET_FILE") {
		t.Fatalf("Load error = %v, want SESSION_SECRET_FILE error", err)
	}
}

func TestUsersFileAndProductionRules(t *testing.T) {
	setDevelopmentEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATA_STORE", "memory")
	t.Setenv("PERMITPAL_USERS", "")
	path := filepath.Join(t.TempDir(), "users")
	if err := os.WriteFile(path, []byte("caleb:"+testHash+"\naiden:"+strings.Replace(testHash, "$2a$", "$2y$", 1)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PERMITPAL_USERS_FILE", path)
	cfg := mustLoad(t)
	if len(cfg.Users) != 2 || !cfg.SecureCookies {
		t.Fatalf("users = %d, secure cookies = %t", len(cfg.Users), cfg.SecureCookies)
	}
}

func TestUsersValidation(t *testing.T) {
	for _, value := range []string{"Aiden:" + testHash, "a:b:" + testHash, "-aiden:" + testHash, strings.Repeat("a", 33) + ":" + testHash, "aiden:plaintext", "aiden:$2a$10$bad", "aiden:" + testHash + "\naiden:" + testHash} {
		if _, err := parseUsers(value); err == nil {
			t.Errorf("accepted invalid users: %q", value)
		}
	}
}

func TestSecretFileSelection(t *testing.T) {
	const key = "PERMITPAL_USERS"
	defaultPath := filepath.Join(t.TempDir(), "default-users")
	explicitPath := filepath.Join(t.TempDir(), "explicit-users")
	if err := os.WriteFile(defaultPath, []byte("default-users"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(explicitPath, []byte("explicit-users"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, direct, path, want string
		fileSet, wantErr         bool
	}{
		{name: "unset uses default", want: "default-users"},
		{name: "explicit empty disables default", fileSet: true},
		{name: "explicit file overrides default", fileSet: true, path: explicitPath, want: "explicit-users"},
		{name: "missing explicit file errors", fileSet: true, path: filepath.Join(t.TempDir(), "missing"), wantErr: true},
		{name: "direct value wins over file", direct: "direct-users", fileSet: true, path: explicitPath, want: "direct-users"},
		{name: "direct value wins over disabled file", direct: "direct-users", fileSet: true, want: "direct-users"},
		{name: "direct value wins over missing file", direct: "direct-users", fileSet: true, path: filepath.Join(t.TempDir(), "missing"), want: "direct-users"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(key, test.direct)
			if test.fileSet {
				t.Setenv(key+"_FILE", test.path)
			} else {
				unsetEnv(t, key+"_FILE")
			}
			got, err := getEnvOrFile(key, defaultPath)
			if (err != nil) != test.wantErr || got != test.want {
				t.Fatalf("got %q, %v; want %q, error=%v", got, err, test.want, test.wantErr)
			}
		})
	}
}

func TestTrustedProxyCIDRs(t *testing.T) {
	setDevelopmentEnv(t)
	for _, tt := range []struct {
		name, value, want string
	}{
		{"default", "", ""},
		{"mixed addresses", " 10.0.1.7/24, 192.0.2.10 ,fd00::/8", "10.0.1.0/24,192.0.2.10/32,fd00::/8"},
		{"IPv4-mapped", "::ffff:10.0.1.0/120, ::ffff:192.0.2.10/128, ::ffff:192.0.2.10", "10.0.1.0/24,192.0.2.10/32,192.0.2.10/32"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TRUSTED_PROXY_CIDRS", tt.value)
			proxies := mustLoad(t).TrustedProxies
			var got []string
			for _, prefix := range proxies {
				got = append(got, prefix.String())
			}
			if strings.Join(got, ",") != tt.want {
				t.Fatalf("trusted proxies = %v, want %s", got, tt.want)
			}
			if len(proxies) > 0 && !proxies[0].Contains(netip.MustParseAddr("10.0.1.5")) {
				t.Fatal("first prefix does not match an unmapped IPv4 address")
			}
		})
	}
}

func TestAppTimezone(t *testing.T) {
	setDevelopmentEnv(t)
	for value, want := range map[string]string{"": "America/New_York", "America/Chicago": "America/Chicago"} {
		t.Setenv("APP_TIMEZONE", value)
		if got := mustLoad(t).Location.String(); got != want {
			t.Fatalf("APP_TIMEZONE=%q: location = %q, want %q", value, got, want)
		}
	}
}
