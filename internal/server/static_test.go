package server

import (
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestPageScriptsCarryTheCSPNonce(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()
	res := doGet(t, http.DefaultClient, ts.URL+"/login")
	body := readBody(t, res)
	// The username Tab handler and the Umami loader are the page's only scripts.
	if inline := assertScriptNonces(t, res, body); inline != 2 || strings.Count(body, "<script") != 2 {
		t.Fatalf("want only 2 inline scripts on the login page: %s", body)
	}
}

func TestDashboardScriptsCarryTheCSPNonce(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()
	client := newCookieClient(t)
	signIn(t, client, ts.URL, "aiden")
	res := doGet(t, client, ts.URL+"/")
	body := readBody(t, res)
	assertScriptNonces(t, res, body)
	if !strings.Contains(body, `<script src="/static/dashboard.js" defer></script>`) {
		t.Fatalf("dashboard does not load /static/dashboard.js with defer: %s", body)
	}
	if strings.Contains(body, "htmx:confirm") {
		t.Fatal("dashboard still inlines its save-queue script")
	}
}

func assertScriptNonces(t *testing.T, res *http.Response, body string) int {
	t.Helper()
	csp := res.Header.Get("Content-Security-Policy")
	_, rest, ok := strings.Cut(csp, "'nonce-")
	nonce, _, _ := strings.Cut(rest, "'")
	if !ok || nonce == "" {
		t.Fatalf("CSP has no nonce: %q", csp)
	}
	// Scripts with a src must be same-origin; every inline script must carry
	// this response's nonce.
	scriptTag := regexp.MustCompile(`(?i)<script\b([^>]*)>`)
	attr := regexp.MustCompile(`([a-zA-Z-]+)(?:="([^"]*)")?`)
	inline := 0
	for _, tag := range scriptTag.FindAllStringSubmatch(body, -1) {
		attrs := map[string]string{}
		for _, a := range attr.FindAllStringSubmatch(tag[1], -1) {
			attrs[strings.ToLower(a[1])] = a[2]
		}
		if src, ok := attrs["src"]; ok {
			if !strings.HasPrefix(src, "/") || strings.HasPrefix(src, "//") {
				t.Fatalf("script %s does not load from this origin", tag[0])
			}
			continue
		}
		inline++
		if attrs["nonce"] != nonce {
			t.Fatalf("inline script %s does not carry nonce %q", tag[0], nonce)
		}
	}
	if inline == 0 {
		t.Fatal("page rendered no inline scripts to check")
	}
	return inline
}

func TestLoginPageLinksTheWebAppManifestAndIcons(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()
	body := readBody(t, doGet(t, http.DefaultClient, ts.URL+"/login"))
	for _, want := range []string{
		`<link rel="manifest" href="/static/site.webmanifest"`,
		`<link rel="apple-touch-icon" href="/static/icons/apple-touch-icon.png?v=3"`,
		`<link rel="icon" href="/favicon.ico?v=3"`,
		`<link rel="icon" href="/static/icons/favicon.svg?v=3"`,
		`<link rel="mask-icon" href="/static/icons/pinned-tab.svg?v=3" color="#f2558f"`,
		`<meta name="theme-color" content="#070b14"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("login page is missing %q: %s", want, body)
		}
	}
}

func TestWebAppManifestIsServedWithItsIcons(t *testing.T) {
	t.Chdir("../..") // The server serves ./static, as in the image.
	ts := newTestServer(t)
	defer ts.Close()

	res := doGet(t, http.DefaultClient, ts.URL+"/static/site.webmanifest")
	raw := readBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("manifest status = %d, want 200", res.StatusCode)
	}
	if got, _, _ := strings.Cut(res.Header.Get("Content-Type"), ";"); got != "application/manifest+json" {
		t.Fatalf("manifest Content-Type = %q, want application/manifest+json", got)
	}

	var manifest struct {
		Name            string `json:"name"`
		StartURL        string `json:"start_url"`
		Display         string `json:"display"`
		BackgroundColor string `json:"background_color"`
		ThemeColor      string `json:"theme_color"`
		Icons           []struct {
			Src   string `json:"src"`
			Sizes string `json:"sizes"`
			Type  string `json:"type"`
		} `json:"icons"`
	}
	if err := json.Unmarshal([]byte(raw), &manifest); err != nil {
		t.Fatalf("manifest is not valid JSON: %v", err)
	}
	if manifest.Name == "" || manifest.StartURL != "/" || manifest.Display != "standalone" || manifest.ThemeColor != "#070b14" || manifest.BackgroundColor != "#070b14" {
		t.Fatalf("manifest is missing installability fields: %+v", manifest)
	}
	sizes := map[string]bool{}
	for _, icon := range manifest.Icons {
		if !strings.HasSuffix(icon.Src, "?v=3") {
			t.Errorf("unversioned icon %s", icon.Src)
		}
		sizes[icon.Sizes] = true
		res := doGet(t, http.DefaultClient, ts.URL+icon.Src)
		_ = readBody(t, res)
		if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != icon.Type {
			t.Fatalf("GET %s: status=%d type=%q, want 200 %q", icon.Src, res.StatusCode, res.Header.Get("Content-Type"), icon.Type)
		}
	}
	if !sizes["192x192"] || !sizes["512x512"] {
		t.Fatalf("manifest needs 192x192 and 512x512 icons, got %v", sizes)
	}

	for path, want := range map[string]string{
		"/favicon.ico":                 "image/x-icon",
		"/static/icons/favicon.svg":    "image/svg+xml",
		"/static/icons/pinned-tab.svg": "image/svg+xml",
	} {
		res = doGet(t, http.DefaultClient, ts.URL+path)
		body := readBody(t, res)
		if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != want || len(body) == 0 {
			t.Fatalf("GET %s: status=%d type=%q bytes=%d", path, res.StatusCode, res.Header.Get("Content-Type"), len(body))
		}
	}

	res = doGet(t, http.DefaultClient, ts.URL+"/static/icons/apple-touch-icon.png?v=3")
	_ = readBody(t, res)
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("apple-touch-icon: status=%d type=%q", res.StatusCode, res.Header.Get("Content-Type"))
	}
}

func TestStylesheetDarkPaletteOverridesEverySchemeToken(t *testing.T) {
	raw, err := os.ReadFile("../../static/styles.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(raw)
	const darkMedia = "@media (prefers-color-scheme: dark) {"
	light, dark, ok := strings.Cut(css, darkMedia)
	if !ok {
		t.Fatalf("styles.css has no %q block", darkMedia)
	}
	if !strings.Contains(css, "color-scheme: light dark;") {
		t.Fatal("styles.css must declare color-scheme: light dark so native controls follow the palette")
	}
	// The block closes at the first rule at column zero after the media query's :root rule.
	dark, _, _ = strings.Cut(dark, "\n}\n")
	_, schemeTokens, ok := strings.Cut(light, "--page-top:")
	if !ok {
		t.Fatal("styles.css has no scheme token section starting at --page-top")
	}
	schemeTokens = "\n  --page-top:" + schemeTokens // restore the indentation the names regexp expects
	names := regexp.MustCompile(`(?m)^\s+(--[a-z0-9-]+):`)
	overridden := map[string]bool{}
	for _, m := range names.FindAllStringSubmatch(dark, -1) {
		overridden[m[1]] = true
	}
	for _, m := range names.FindAllStringSubmatch(schemeTokens, -1) {
		if !overridden[m[1]] {
			t.Errorf("dark palette does not override %s", m[1])
		}
	}
}

func TestStaticFilesServeWithoutDirectoryListings(t *testing.T) {
	t.Chdir("../..") // The server serves ./static, as in the image.
	ts := newTestServer(t)
	defer ts.Close()
	for path, want := range map[string]int{
		"/static/styles.css":                          http.StatusOK,
		"/static/assets/permitpal-logo-mark.png":      http.StatusOK,
		"/static/":                                    http.StatusNotFound,
		"/static/assets/":                             http.StatusNotFound,
		"/static/assets":                              http.StatusNotFound,
		"/static/assets/permitpal-logo-mark.png/oops": http.StatusNotFound,
	} {
		res := doGet(t, http.DefaultClient, ts.URL+path)
		body := readBody(t, res)
		if res.StatusCode != want || strings.Contains(body, "<a href=") {
			t.Fatalf("GET %s: status=%d, want %d; body=%.200s", path, res.StatusCode, want, body)
		}
	}
}

func TestOnlyRoadFilesAreImmutable(t *testing.T) {
	t.Chdir("../..")
	ts := newTestServer(t)
	defer ts.Close()
	for _, tc := range []struct {
		path   string
		status int
		cache  string
	}{
		{"road/v1/relief.webp", 200, "public, max-age=31536000, immutable"},
		{"road/v1/missing.webp", 404, ""},
		{"road/v1/", 404, ""},
		{"road/../styles.css", 200, ""},
		{"styles.css", 200, ""},
		{"icons/favicon.svg", 200, ""},
	} {
		res := doGet(t, http.DefaultClient, ts.URL+"/static/"+tc.path)
		body := readBody(t, res)
		if got := res.Header.Get("Cache-Control"); got != tc.cache || res.StatusCode != tc.status || (tc.status == 404 && body != "404 page not found\n") {
			t.Errorf("%s: %d cache %q body %.40s", tc.path, res.StatusCode, got, body)
		}
	}
}
