package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/mstgnz/self-hosted-url-shortener/database"
	"github.com/mstgnz/self-hosted-url-shortener/service"
)

// integrationEnv wires a real SQLite database, the real service, the real templates and
// the real router behind an httptest server.
type integrationEnv struct {
	t      *testing.T
	server *httptest.Server
	client *http.Client
	svc    *service.URLService
}

func newIntegrationEnv(t *testing.T, username, password string) *integrationEnv {
	t.Helper()

	db, err := database.New(filepath.Join(t.TempDir(), "integration.db"))
	if err != nil {
		t.Fatalf("Failed to open database: %v", err)
	}
	svc := service.New(db)

	h, err := NewHTTPHandler(svc, "http://short.test", filepath.Join("..", "templates"))
	if err != nil {
		db.Close()
		t.Fatalf("Failed to create HTTP handler: %v", err)
	}

	router := chi.NewRouter()
	h.SetupRoutes(router, username, password)
	server := httptest.NewServer(router)

	// Do not follow redirects so Location headers can be asserted
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       10 * time.Second,
	}

	t.Cleanup(func() {
		server.Close()
		// The redirect handler records clicks asynchronously. Give any in-flight write a
		// moment to finish before the database is closed (no assertion on click counts).
		time.Sleep(100 * time.Millisecond)
		db.Close()
	})

	return &integrationEnv{t: t, server: server, client: client, svc: svc}
}

func (e *integrationEnv) do(method, path, body, contentType string, creds ...string) (*http.Response, string) {
	e.t.Helper()
	req, err := http.NewRequest(method, e.server.URL+path, strings.NewReader(body))
	if err != nil {
		e.t.Fatalf("Failed to build request: %v", err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if len(creds) == 2 {
		req.SetBasicAuth(creds[0], creds[1])
	}
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatalf("Request %s %s failed: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatalf("Failed to read response body: %v", err)
	}
	return resp, string(data)
}

func (e *integrationEnv) apiLongURL(code string, creds ...string) string {
	e.t.Helper()
	resp, body := e.do(http.MethodGet, "/api/url/"+code, "", "", creds...)
	if resp.StatusCode != http.StatusOK {
		e.t.Fatalf("GET /api/url/%s: expected %d, got %d (%s)", code, http.StatusOK, resp.StatusCode, body)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		e.t.Fatalf("Failed to decode API response: %v", err)
	}
	got, _ := payload["long_url"].(string)
	return got
}

func (e *integrationEnv) redirectLocation(code string) string {
	e.t.Helper()
	resp, body := e.do(http.MethodGet, "/"+code, "", "")
	if resp.StatusCode != http.StatusFound {
		e.t.Fatalf("GET /%s: expected %d, got %d (%s)", code, http.StatusFound, resp.StatusCode, body)
	}
	return resp.Header.Get("Location")
}

func (e *integrationEnv) create(code, longURL string) {
	e.t.Helper()
	payload, _ := json.Marshal(map[string]string{"url": longURL, "custom_code": code})
	resp, body := e.do(http.MethodPost, "/api/shorten", string(payload), "application/json")
	if resp.StatusCode != http.StatusOK {
		e.t.Fatalf("POST /api/shorten: expected %d, got %d (%s)", http.StatusOK, resp.StatusCode, body)
	}
}

func TestIntegrationUpdateViaAPI(t *testing.T) {
	env := newIntegrationEnv(t, "", "")
	env.create("abc", "https://example.com")

	if got := env.redirectLocation("abc"); got != "https://example.com" {
		t.Fatalf("Expected initial redirect to 'https://example.com', got '%s'", got)
	}

	resp, body := env.do(http.MethodPut, "/api/url/abc", `{"long_url": "https://updated.example.org/path"}`, "application/json")
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("PUT: expected %d, got %d (%s)", http.StatusNoContent, resp.StatusCode, body)
	}
	if body != "" {
		t.Errorf("Expected empty body on 204, got %q", body)
	}

	if got := env.apiLongURL("abc"); got != "https://updated.example.org/path" {
		t.Errorf("GET /api/url/abc: expected updated long_url, got '%s'", got)
	}
	if got := env.redirectLocation("abc"); got != "https://updated.example.org/path" {
		t.Errorf("GET /abc: expected redirect to updated destination, got '%s'", got)
	}

	// The short code is unchanged and still the only identity of the link
	stored, err := env.svc.GetURL("abc")
	if err != nil || stored == nil {
		t.Fatalf("Failed to load stored URL: %v", err)
	}
	if stored.ShortCode != "abc" {
		t.Errorf("Expected short code 'abc', got '%s'", stored.ShortCode)
	}
}

func TestIntegrationUpdateViaForm(t *testing.T) {
	env := newIntegrationEnv(t, "", "")
	env.create("abc", "https://example.com")

	// Edit page is prepopulated with the current destination and a real form
	resp, body := env.do(http.MethodGet, "/urls/abc/edit", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET edit page: expected %d, got %d", http.StatusOK, resp.StatusCode)
	}
	for _, want := range []string{
		`action="/urls/abc/edit"`,
		`name="long_url"`,
		`value="https://example.com"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("Edit page is missing %s", want)
		}
	}

	// Scheme-less input is normalized exactly like on create
	form := url.Values{"long_url": {"updated.example.org"}}.Encode()
	resp, body = env.do(http.MethodPost, "/urls/abc/edit", form, "application/x-www-form-urlencoded")
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("POST edit: expected %d, got %d (%s)", http.StatusSeeOther, resp.StatusCode, body)
	}
	if loc := resp.Header.Get("Location"); loc != "/urls?updated=abc" {
		t.Fatalf("Expected redirect to '/urls?updated=abc', got '%s'", loc)
	}

	if got := env.apiLongURL("abc"); got != "https://updated.example.org" {
		t.Errorf("GET /api/url/abc: expected 'https://updated.example.org', got '%s'", got)
	}
	if got := env.redirectLocation("abc"); got != "https://updated.example.org" {
		t.Errorf("GET /abc: expected redirect to updated destination, got '%s'", got)
	}

	// The list page shows the new destination and the confirmation notice
	resp, body = env.do(http.MethodGet, "/urls?updated=abc", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /urls: expected %d, got %d", http.StatusOK, resp.StatusCode)
	}
	if !strings.Contains(body, "https://updated.example.org") {
		t.Errorf("List page does not show the updated destination")
	}
	if !strings.Contains(body, "Updated destination for abc.") {
		t.Errorf("List page does not show the update notice")
	}
	if !strings.Contains(body, `href="/urls/abc/edit"`) {
		t.Errorf("List page does not link to the edit page with the real code")
	}
}

func TestIntegrationInvalidRequestsKeepOldDestination(t *testing.T) {
	env := newIntegrationEnv(t, "", "")
	env.create("abc", "https://example.com")

	assertUnchanged := func(t *testing.T) {
		t.Helper()
		if got := env.apiLongURL("abc"); got != "https://example.com" {
			t.Errorf("Expected API destination unchanged, got '%s'", got)
		}
		if got := env.redirectLocation("abc"); got != "https://example.com" {
			t.Errorf("Expected redirect unchanged, got '%s'", got)
		}
	}

	apiCases := []struct {
		name string
		body string
	}{
		{"InvalidDestination", `{"long_url": "javascript:alert(1)"}`},
		{"EmptyDestination", `{"long_url": ""}`},
		{"MissingField", `{}`},
		{"MalformedJSON", `{"long_url": `},
		{"UnsupportedField", `{"short_code": "other", "long_url": "https://example.org"}`},
		{"TwoConcatenatedObjects", `{"long_url": "https://one.example.org"}{"long_url": "https://two.example.org"}`},
	}
	for _, tc := range apiCases {
		t.Run("API_"+tc.name, func(t *testing.T) {
			resp, body := env.do(http.MethodPut, "/api/url/abc", tc.body, "application/json")
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("Expected %d, got %d (%s)", http.StatusBadRequest, resp.StatusCode, body)
			}
			assertUnchanged(t)
		})
	}

	t.Run("API_UnknownCode", func(t *testing.T) {
		resp, _ := env.do(http.MethodPut, "/api/url/missing", `{"long_url": "https://example.org"}`, "application/json")
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("Expected %d, got %d", http.StatusNotFound, resp.StatusCode)
		}
		resp, _ = env.do(http.MethodGet, "/api/url/missing", "", "")
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("Expected update of unknown code not to create it, got %d", resp.StatusCode)
		}
	})

	t.Run("Form_InvalidDestinationRerendersForm", func(t *testing.T) {
		form := url.Values{"long_url": {"javascript:alert(1)"}}.Encode()
		resp, body := env.do(http.MethodPost, "/urls/abc/edit", form, "application/x-www-form-urlencoded")
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("Expected %d, got %d", http.StatusBadRequest, resp.StatusCode)
		}
		if !strings.Contains(body, `action="/urls/abc/edit"`) {
			t.Errorf("Expected the edit form to be re-rendered")
		}
		if !strings.Contains(body, "Please enter a valid URL") {
			t.Errorf("Expected validation error in the edit form")
		}
		if !strings.Contains(body, "javascript:alert(1)") {
			t.Errorf("Expected submitted value to be preserved")
		}
		assertUnchanged(t)
	})

	t.Run("Form_EmptyDestination", func(t *testing.T) {
		form := url.Values{"long_url": {"   "}}.Encode()
		resp, _ := env.do(http.MethodPost, "/urls/abc/edit", form, "application/x-www-form-urlencoded")
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("Expected %d, got %d", http.StatusBadRequest, resp.StatusCode)
		}
		assertUnchanged(t)
	})

	t.Run("Form_UnknownCode", func(t *testing.T) {
		form := url.Values{"long_url": {"https://example.org"}}.Encode()
		resp, _ := env.do(http.MethodPost, "/urls/missing/edit", form, "application/x-www-form-urlencoded")
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("Expected %d, got %d", http.StatusNotFound, resp.StatusCode)
		}
		resp, _ = env.do(http.MethodGet, "/urls/missing/edit", "", "")
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("Expected edit page of unknown code to return %d, got %d", http.StatusNotFound, resp.StatusCode)
		}
	})

	t.Run("Form_HTMLEscapedInErrorView", func(t *testing.T) {
		payload := `javascript:"><script>alert(1)</script>`
		form := url.Values{"long_url": {payload}}.Encode()
		resp, body := env.do(http.MethodPost, "/urls/abc/edit", form, "application/x-www-form-urlencoded")
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("Expected %d, got %d", http.StatusBadRequest, resp.StatusCode)
		}
		if strings.Contains(body, "<script>alert(1)</script>") {
			t.Errorf("Submitted value was reflected unescaped")
		}
		assertUnchanged(t)
	})
}

func TestIntegrationBasicAuthBoundary(t *testing.T) {
	const user, pass = "admin", "s3cret"
	env := newIntegrationEnv(t, user, pass)

	if _, err := env.svc.ShortenURL("https://example.com", "abc"); err != nil {
		t.Fatalf("Failed to seed URL: %v", err)
	}

	form := url.Values{"long_url": {"https://hacked.example.org"}}.Encode()
	unauth := []struct {
		name, method, path, body, contentType string
	}{
		{"EditPage", http.MethodGet, "/urls/abc/edit", "", ""},
		{"EditSubmit", http.MethodPost, "/urls/abc/edit", form, "application/x-www-form-urlencoded"},
		{"APIUpdate", http.MethodPut, "/api/url/abc", `{"long_url": "https://hacked.example.org"}`, "application/json"},
	}
	for _, tc := range unauth {
		t.Run(tc.name+"_Unauthorized", func(t *testing.T) {
			resp, _ := env.do(tc.method, tc.path, tc.body, tc.contentType)
			if resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("Expected %d, got %d", http.StatusUnauthorized, resp.StatusCode)
			}
		})
	}

	// None of the unauthenticated attempts changed anything
	if got := env.redirectLocation("abc"); got != "https://example.com" {
		t.Fatalf("Unauthenticated requests changed the destination to '%s'", got)
	}

	// Authenticated update works and the public redirect (no credentials) follows it
	resp, body := env.do(http.MethodPut, "/api/url/abc", `{"long_url": "https://updated.example.org"}`, "application/json", user, pass)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("Authenticated PUT: expected %d, got %d (%s)", http.StatusNoContent, resp.StatusCode, body)
	}
	if got := env.apiLongURL("abc", user, pass); got != "https://updated.example.org" {
		t.Errorf("Expected updated long_url via authenticated API, got '%s'", got)
	}
	if got := env.redirectLocation("abc"); got != "https://updated.example.org" {
		t.Errorf("Expected public redirect to the updated destination, got '%s'", got)
	}
}
