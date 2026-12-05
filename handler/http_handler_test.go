package handler

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/mstgnz/self-hosted-url-shortener/model"
	"github.com/mstgnz/self-hosted-url-shortener/service"
)

// MockURLService is a mock implementation of the URL service for testing
type MockURLService struct {
	urls      map[string]*model.URL
	id        int64
	listErr   error
	deleteErr error
	getErr    error
	updateErr error

	// updateCalls records every UpdateURL invocation as {code, longURL}
	updateCalls [][2]string
}

// NewMockURLService creates a new mock URL service
func NewMockURLService() *MockURLService {
	return &MockURLService{
		urls: make(map[string]*model.URL),
		id:   1,
	}
}

func (m *MockURLService) ShortenURL(longURL, customCode string) (*model.URL, error) {
	shortCode := customCode
	if shortCode == "" {
		shortCode = "generated"
	}

	if _, exists := m.urls[shortCode]; exists && customCode != "" {
		return nil, &model.ErrCustomCodeAlreadyExists{Code: customCode}
	}

	u := &model.URL{
		ID:        m.id,
		ShortCode: shortCode,
		LongURL:   longURL,
		CreatedAt: time.Now(),
		Clicks:    0,
	}
	m.id++
	m.urls[shortCode] = u
	return u, nil
}

func (m *MockURLService) GetURL(shortCode string) (*model.URL, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	u, exists := m.urls[shortCode]
	if !exists {
		return nil, nil
	}
	return u, nil
}

func (m *MockURLService) RecordClick(shortCode string) error {
	u, exists := m.urls[shortCode]
	if !exists {
		return &model.ErrURLNotFound{Code: shortCode}
	}
	u.Clicks++
	return nil
}

func (m *MockURLService) ListURLs() ([]*model.URL, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	urls := make([]*model.URL, 0, len(m.urls))
	for _, u := range m.urls {
		urls = append(urls, u)
	}
	return urls, nil
}

// UpdateURL records the call, returns the injected updateErr if set, and otherwise
// mimics the real service: unknown codes yield ErrURLNotFound, known codes get the
// new destination.
func (m *MockURLService) UpdateURL(shortCode, longURL string) error {
	m.updateCalls = append(m.updateCalls, [2]string{shortCode, longURL})
	if m.updateErr != nil {
		return m.updateErr
	}
	u, exists := m.urls[shortCode]
	if !exists {
		return &model.ErrURLNotFound{Code: shortCode}
	}
	u.LongURL = longURL
	return nil
}

func (m *MockURLService) DeleteURL(shortCode string) error {
	if m.deleteErr != nil {
		return m.deleteErr
	}
	delete(m.urls, shortCode)
	return nil
}

func (m *MockURLService) GenerateQRCode(shortURL string) ([]byte, error) {
	return []byte("mock-qr-code"), nil
}

// Ensure MockURLService implements service.URLService interface
var _ service.URLServiceInterface = (*MockURLService)(nil)

const mockTemplateText = `
{{ define "base.html" }}{{ if .edit }}edit|code={{ .editCode }}|long_url={{ .long_url }}|error={{ .error }}{{ else if .error }}error: {{ .error }}{{ else if .urls }}list|updated={{ .updated }}{{ else }}ok{{ end }}{{ end }}
{{ define "error-content" }}error: {{ .error }}{{ end }}
`

func setupTestHandler(t *testing.T) (*HTTPHandler, *MockURLService) {
	t.Helper()
	mockService := NewMockURLService()

	tmpl, err := template.New("main").Funcs(template.FuncMap{
		"formatTime": func(t time.Time) string { return t.Format("2006-01-02") },
		"truncate":   func(s string, n int) string { return s },
	}).Parse(mockTemplateText)
	if err != nil {
		t.Fatalf("Failed to create mock template: %v", err)
	}

	h := &HTTPHandler{
		urlService: mockService,
		baseURL:    "http://localhost:8080",
		templates:  tmpl,
	}

	return h, mockService
}

func withYear(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), currentYearKey, "2024"))
}

func withChiParam(r *http.Request, key, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

func TestIndexHandler(t *testing.T) {
	h, _ := setupTestHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = withYear(req)
	w := httptest.NewRecorder()

	h.indexHandler(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected %d, got %d", http.StatusOK, w.Code)
	}
}

func TestListURLsHandler(t *testing.T) {
	t.Run("Success", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "test1")
		svc.ShortenURL("https://example.org", "test2")

		req := httptest.NewRequest(http.MethodGet, "/urls", nil)
		req = withYear(req)
		w := httptest.NewRecorder()

		h.listURLsHandler(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected %d, got %d", http.StatusOK, w.Code)
		}
	})

	t.Run("ServiceError", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.listErr = errors.New("db down")

		req := httptest.NewRequest(http.MethodGet, "/urls", nil)
		req = withYear(req)
		w := httptest.NewRecorder()

		h.listURLsHandler(w, req)

		if w.Code != http.StatusInternalServerError {
			t.Errorf("Expected %d, got %d", http.StatusInternalServerError, w.Code)
		}
	})
}

func TestShortenURLHandler(t *testing.T) {
	t.Run("ValidURL", func(t *testing.T) {
		h, _ := setupTestHandler(t)

		form := url.Values{}
		form.Set("url", "https://example.com")
		form.Set("custom_code", "mycode")
		req := httptest.NewRequest(http.MethodPost, "/shorten", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req = withYear(req)
		w := httptest.NewRecorder()

		h.shortenURLHandler(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected %d, got %d", http.StatusOK, w.Code)
		}
	})

	t.Run("MissingURL", func(t *testing.T) {
		h, _ := setupTestHandler(t)

		form := url.Values{}
		req := httptest.NewRequest(http.MethodPost, "/shorten", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req = withYear(req)
		w := httptest.NewRecorder()

		h.shortenURLHandler(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected %d, got %d", http.StatusBadRequest, w.Code)
		}
	})

	t.Run("DuplicateCustomCode", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "taken")

		form := url.Values{}
		form.Set("url", "https://other.com")
		form.Set("custom_code", "taken")
		req := httptest.NewRequest(http.MethodPost, "/shorten", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req = withYear(req)
		w := httptest.NewRecorder()

		h.shortenURLHandler(w, req)

		if w.Code != http.StatusConflict {
			t.Errorf("Expected %d, got %d", http.StatusConflict, w.Code)
		}
	})
}

func TestDeleteURLHandler(t *testing.T) {
	t.Run("ExistingCode", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "todelete")

		req := httptest.NewRequest(http.MethodGet, "/delete/todelete", nil)
		req = withChiParam(req, "code", "todelete")
		w := httptest.NewRecorder()

		h.deleteURLHandler(w, req)

		if w.Code != http.StatusFound {
			t.Errorf("Expected %d, got %d", http.StatusFound, w.Code)
		}
		if loc := w.Header().Get("Location"); loc != "/urls" {
			t.Errorf("Expected redirect to '/urls', got '%s'", loc)
		}
	})

	t.Run("ServiceError", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.deleteErr = errors.New("db error")

		req := httptest.NewRequest(http.MethodGet, "/delete/x", nil)
		req = withChiParam(withYear(req), "code", "x")
		w := httptest.NewRecorder()

		h.deleteURLHandler(w, req)

		if w.Code != http.StatusInternalServerError {
			t.Errorf("Expected %d, got %d", http.StatusInternalServerError, w.Code)
		}
	})
}

func TestRedirectHandler(t *testing.T) {
	t.Run("ExistingCode", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "test")

		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req = withChiParam(req, "code", "test")
		w := httptest.NewRecorder()

		h.redirectHandler(w, req)

		resp := w.Result()
		if resp.StatusCode != http.StatusFound {
			t.Errorf("Expected %d, got %d", http.StatusFound, resp.StatusCode)
		}
		if resp.Header.Get("Location") != "https://example.com" {
			t.Errorf("Expected redirect to 'https://example.com', got '%s'", resp.Header.Get("Location"))
		}
	})

	t.Run("NonExistentCode", func(t *testing.T) {
		h, _ := setupTestHandler(t)

		req := httptest.NewRequest(http.MethodGet, "/missing", nil)
		req = withChiParam(req, "code", "missing")
		w := httptest.NewRecorder()

		h.redirectHandler(w, req)

		if w.Code != http.StatusNotFound {
			t.Errorf("Expected %d, got %d", http.StatusNotFound, w.Code)
		}
	})

	t.Run("ServiceError", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.getErr = errors.New("db error")

		req := httptest.NewRequest(http.MethodGet, "/x", nil)
		req = withChiParam(req, "code", "x")
		w := httptest.NewRecorder()

		h.redirectHandler(w, req)

		if w.Code != http.StatusInternalServerError {
			t.Errorf("Expected %d, got %d", http.StatusInternalServerError, w.Code)
		}
	})
}

func TestQRCodeHandler(t *testing.T) {
	h, _ := setupTestHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/qr/test", nil)
	req = withChiParam(req, "code", "test")
	w := httptest.NewRecorder()

	h.qrCodeHandler(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected %d, got %d", http.StatusOK, w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Expected Content-Type 'image/png', got '%s'", ct)
	}
}

func TestAPIHandlers(t *testing.T) {
	t.Run("APIShortenURL", func(t *testing.T) {
		h, _ := setupTestHandler(t)

		body := `{"url": "https://example.com", "custom_code": "api-test"}`
		req := httptest.NewRequest(http.MethodPost, "/api/shorten", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		h.apiShortenURLHandler(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected %d, got %d", http.StatusOK, w.Code)
		}
		var resp map[string]any
		if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if resp["short_code"] != "api-test" {
			t.Errorf("Expected short_code 'api-test', got '%v'", resp["short_code"])
		}
		if resp["long_url"] != "https://example.com" {
			t.Errorf("Expected long_url 'https://example.com', got '%v'", resp["long_url"])
		}
	})

	t.Run("APIShortenURL_MissingURL", func(t *testing.T) {
		h, _ := setupTestHandler(t)

		req := httptest.NewRequest(http.MethodPost, "/api/shorten", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		h.apiShortenURLHandler(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected %d, got %d", http.StatusBadRequest, w.Code)
		}
	})

	t.Run("APIShortenURL_DuplicateCode", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "taken")

		body := `{"url": "https://other.com", "custom_code": "taken"}`
		req := httptest.NewRequest(http.MethodPost, "/api/shorten", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		h.apiShortenURLHandler(w, req)

		if w.Code != http.StatusConflict {
			t.Errorf("Expected %d, got %d", http.StatusConflict, w.Code)
		}
	})

	t.Run("APIListURLs", func(t *testing.T) {
		h, _ := setupTestHandler(t)

		req := httptest.NewRequest(http.MethodGet, "/api/urls", nil)
		w := httptest.NewRecorder()

		h.apiListURLsHandler(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected %d, got %d", http.StatusOK, w.Code)
		}
	})

	t.Run("APIListURLs_ServiceError", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.listErr = errors.New("db down")

		req := httptest.NewRequest(http.MethodGet, "/api/urls", nil)
		w := httptest.NewRecorder()

		h.apiListURLsHandler(w, req)

		if w.Code != http.StatusInternalServerError {
			t.Errorf("Expected %d, got %d", http.StatusInternalServerError, w.Code)
		}
	})

	t.Run("APIGetURL_Found", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "api-test")

		req := httptest.NewRequest(http.MethodGet, "/api/url/api-test", nil)
		req = withChiParam(req, "code", "api-test")
		w := httptest.NewRecorder()

		h.apiGetURLHandler(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected %d, got %d", http.StatusOK, w.Code)
		}
		var resp map[string]any
		if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if resp["short_code"] != "api-test" {
			t.Errorf("Expected short_code 'api-test', got '%v'", resp["short_code"])
		}
	})

	t.Run("APIGetURL_NotFound", func(t *testing.T) {
		h, _ := setupTestHandler(t)

		req := httptest.NewRequest(http.MethodGet, "/api/url/missing", nil)
		req = withChiParam(req, "code", "missing")
		w := httptest.NewRecorder()

		h.apiGetURLHandler(w, req)

		if w.Code != http.StatusNotFound {
			t.Errorf("Expected %d, got %d", http.StatusNotFound, w.Code)
		}
	})

	t.Run("APIDeleteURL", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "api-test")

		req := httptest.NewRequest(http.MethodDelete, "/api/url/api-test", nil)
		req = withChiParam(req, "code", "api-test")
		w := httptest.NewRecorder()

		h.apiDeleteURLHandler(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected %d, got %d", http.StatusOK, w.Code)
		}
	})

	t.Run("APIDeleteURL_ServiceError", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.deleteErr = errors.New("db error")

		req := httptest.NewRequest(http.MethodDelete, "/api/url/x", nil)
		req = withChiParam(req, "code", "x")
		w := httptest.NewRecorder()

		h.apiDeleteURLHandler(w, req)

		if w.Code != http.StatusInternalServerError {
			t.Errorf("Expected %d, got %d", http.StatusInternalServerError, w.Code)
		}
	})

	t.Run("APIShortenURL_InvalidBody", func(t *testing.T) {
		h, _ := setupTestHandler(t)

		req := httptest.NewRequest(http.MethodPost, "/api/shorten", strings.NewReader("not-json"))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		h.apiShortenURLHandler(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected %d, got %d", http.StatusBadRequest, w.Code)
		}
	})
}

func TestClassifyServiceError(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{"InvalidURL", &model.ErrInvalidURL{URL: "bad"}, http.StatusBadRequest},
		{"InvalidCode", &model.ErrInvalidCode{Code: "x", Reason: "reserved"}, http.StatusBadRequest},
		{"CodeInUse", &model.ErrCustomCodeAlreadyExists{Code: "taken"}, http.StatusConflict},
		{"UnknownError", errors.New("some db error"), http.StatusInternalServerError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			status, _ := classifyServiceError(tc.err)
			if status != tc.wantStatus {
				t.Errorf("Expected %d, got %d", tc.wantStatus, status)
			}
		})
	}
}

// --- URLSRT-33: edit destination of existing short URLs ---

func newFormRequest(method, target string, form url.Values) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func TestEditURLPageHandler(t *testing.T) {
	t.Run("PrepopulatedForm", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com/original", "abc")

		req := withChiParam(withYear(httptest.NewRequest(http.MethodGet, "/urls/abc/edit", nil)), "code", "abc")
		w := httptest.NewRecorder()

		h.editURLPageHandler(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected %d, got %d", http.StatusOK, w.Code)
		}
		body := w.Body.String()
		if !strings.Contains(body, "edit|code=abc|long_url=https://example.com/original|error=") {
			t.Errorf("Expected edit view with prepopulated destination and no error, got %q", body)
		}
	})

	t.Run("NotFound", func(t *testing.T) {
		h, _ := setupTestHandler(t)

		req := withChiParam(withYear(httptest.NewRequest(http.MethodGet, "/urls/missing/edit", nil)), "code", "missing")
		w := httptest.NewRecorder()

		h.editURLPageHandler(w, req)

		if w.Code != http.StatusNotFound {
			t.Errorf("Expected %d, got %d", http.StatusNotFound, w.Code)
		}
		if strings.HasPrefix(w.Body.String(), "edit|") {
			t.Errorf("Expected error page, not the edit form, got %q", w.Body.String())
		}
	})

	t.Run("ServiceError", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.getErr = errors.New("db down")

		req := withChiParam(withYear(httptest.NewRequest(http.MethodGet, "/urls/abc/edit", nil)), "code", "abc")
		w := httptest.NewRecorder()

		h.editURLPageHandler(w, req)

		if w.Code != http.StatusInternalServerError {
			t.Errorf("Expected %d, got %d", http.StatusInternalServerError, w.Code)
		}
	})
}

func TestEditURLSubmitHandler(t *testing.T) {
	submit := func(h *HTTPHandler, code string, form url.Values) *httptest.ResponseRecorder {
		req := withChiParam(withYear(newFormRequest(http.MethodPost, "/urls/"+code+"/edit", form)), "code", code)
		w := httptest.NewRecorder()
		h.editURLSubmitHandler(w, req)
		return w
	}

	t.Run("Success", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "abc")

		w := submit(h, "abc", url.Values{"long_url": {"https://updated.example.org"}})

		if w.Code != http.StatusSeeOther {
			t.Fatalf("Expected %d, got %d", http.StatusSeeOther, w.Code)
		}
		if loc := w.Header().Get("Location"); loc != "/urls?updated=abc" {
			t.Errorf("Expected redirect to '/urls?updated=abc', got '%s'", loc)
		}
		if got := svc.urls["abc"].LongURL; got != "https://updated.example.org" {
			t.Errorf("Expected destination to be updated, got '%s'", got)
		}
	})

	t.Run("SuccessEscapesCodeInRedirect", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "a&b=c")

		w := submit(h, "a&b=c", url.Values{"long_url": {"https://updated.example.org"}})

		if w.Code != http.StatusSeeOther {
			t.Fatalf("Expected %d, got %d", http.StatusSeeOther, w.Code)
		}
		if loc := w.Header().Get("Location"); loc != "/urls?updated=a%26b%3Dc" {
			t.Errorf("Expected escaped code in redirect, got '%s'", loc)
		}
	})

	t.Run("InvalidURLRerendersEditForm", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "abc")
		svc.updateErr = &model.ErrInvalidURL{URL: "not a url"}

		w := submit(h, "abc", url.Values{"long_url": {"not a url"}})

		if w.Code != http.StatusBadRequest {
			t.Fatalf("Expected %d, got %d", http.StatusBadRequest, w.Code)
		}
		want := "edit|code=abc|long_url=not a url|error=Please enter a valid URL"
		if got := w.Body.String(); got != want {
			t.Errorf("Expected edit view %q (submitted value preserved), got %q", want, got)
		}
		if w.Header().Get("Location") != "" {
			t.Errorf("Expected no redirect on validation failure")
		}
	})

	t.Run("NotFound", func(t *testing.T) {
		h, _ := setupTestHandler(t)

		w := submit(h, "missing", url.Values{"long_url": {"https://example.org"}})

		if w.Code != http.StatusNotFound {
			t.Errorf("Expected %d, got %d", http.StatusNotFound, w.Code)
		}
		if strings.HasPrefix(w.Body.String(), "edit|") {
			t.Errorf("Expected error page, not the edit form, got %q", w.Body.String())
		}
	})

	t.Run("OperationalError", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "abc")
		svc.updateErr = errors.New("db down")

		w := submit(h, "abc", url.Values{"long_url": {"https://example.org"}})

		if w.Code != http.StatusInternalServerError {
			t.Errorf("Expected %d, got %d", http.StatusInternalServerError, w.Code)
		}
		if strings.Contains(w.Body.String(), "db down") {
			t.Errorf("Internal error details must not leak into the response: %q", w.Body.String())
		}
	})

	t.Run("OversizedBodyRejected", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "abc")

		huge := "https://example.org/" + strings.Repeat("a", maxBodyBytes+1)
		w := submit(h, "abc", url.Values{"long_url": {huge}})

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected %d, got %d", http.StatusBadRequest, w.Code)
		}
		if len(svc.updateCalls) != 0 {
			t.Errorf("Expected service not to be called, got %v", svc.updateCalls)
		}
	})
}

func TestAPIUpdateURLHandler(t *testing.T) {
	put := func(h *HTTPHandler, code, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, "/api/url/"+code, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = withChiParam(req, "code", code)
		w := httptest.NewRecorder()
		h.apiUpdateURLHandler(w, req)
		return w
	}

	t.Run("Success", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "abc")

		w := put(h, "abc", `{"long_url": "https://updated.example.org"}`)

		if w.Code != http.StatusNoContent {
			t.Fatalf("Expected %d, got %d", http.StatusNoContent, w.Code)
		}
		if w.Body.Len() != 0 {
			t.Errorf("Expected empty body, got %q", w.Body.String())
		}
		if got := svc.urls["abc"].LongURL; got != "https://updated.example.org" {
			t.Errorf("Expected destination to be updated, got '%s'", got)
		}
	})

	t.Run("TrailingWhitespaceAllowed", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "abc")

		w := put(h, "abc", "{\"long_url\": \"https://updated.example.org\"}\n  \n")

		if w.Code != http.StatusNoContent {
			t.Errorf("Expected %d, got %d", http.StatusNoContent, w.Code)
		}
	})

	badRequests := []struct {
		name string
		body string
		want string
	}{
		{"MalformedJSON", `not-json`, "Invalid request body"},
		{"TruncatedJSON", `{"long_url": "https://example.org"`, "Invalid request body"},
		{"EmptyBody", ``, "Invalid request body"},
		{"MissingField", `{}`, "long_url is required"},
		{"EmptyLongURL", `{"long_url": ""}`, "long_url is required"},
		{"WhitespaceLongURL", `{"long_url": "   "}`, "long_url is required"},
		{"UnsupportedFieldShortCode", `{"short_code": "other", "long_url": "https://example.org"}`, "Invalid request body"},
		{"UnsupportedFieldOnly", `{"short_code": "other"}`, "Invalid request body"},
		{"WrongType", `{"long_url": 42}`, "Invalid request body"},
		{"TwoConcatenatedObjects", `{"long_url": "https://one.example.org"}{"long_url": "https://two.example.org"}`, "Invalid request body"},
		{"TwoObjectsSeparatedByWhitespace", "{\"long_url\": \"https://one.example.org\"}\n{\"long_url\": \"https://two.example.org\"}", "Invalid request body"},
		{"TrailingGarbage", `{"long_url": "https://one.example.org"} garbage`, "Invalid request body"},
		{"TrailingScalar", `{"long_url": "https://one.example.org"} 1`, "Invalid request body"},
	}
	for _, tc := range badRequests {
		t.Run("BadRequest_"+tc.name, func(t *testing.T) {
			h, svc := setupTestHandler(t)
			svc.ShortenURL("https://example.com", "abc")

			w := put(h, "abc", tc.body)

			if w.Code != http.StatusBadRequest {
				t.Fatalf("Expected %d, got %d", http.StatusBadRequest, w.Code)
			}
			if got := strings.TrimSpace(w.Body.String()); got != tc.want {
				t.Errorf("Expected plain-text error %q, got %q", tc.want, got)
			}
			if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
				t.Errorf("Expected text/plain error, got Content-Type '%s'", ct)
			}
			if len(svc.updateCalls) != 0 {
				t.Errorf("Expected service not to be called, got %v", svc.updateCalls)
			}
			if got := svc.urls["abc"].LongURL; got != "https://example.com" {
				t.Errorf("Expected destination unchanged, got '%s'", got)
			}
		})
	}

	t.Run("BadRequest_OversizedBody", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "abc")

		body := `{"long_url": "https://example.org/` + strings.Repeat("a", maxBodyBytes) + `"}`
		w := put(h, "abc", body)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected %d, got %d", http.StatusBadRequest, w.Code)
		}
		if len(svc.updateCalls) != 0 {
			t.Errorf("Expected service not to be called, got %v", svc.updateCalls)
		}
	})

	t.Run("InvalidURL", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "abc")
		svc.updateErr = &model.ErrInvalidURL{URL: "javascript:alert(1)"}

		w := put(h, "abc", `{"long_url": "javascript:alert(1)"}`)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("Expected %d, got %d", http.StatusBadRequest, w.Code)
		}
		if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
			t.Errorf("Expected text/plain error, got Content-Type '%s'", ct)
		}
	})

	t.Run("NotFound", func(t *testing.T) {
		h, _ := setupTestHandler(t)

		w := put(h, "missing", `{"long_url": "https://example.org"}`)

		if w.Code != http.StatusNotFound {
			t.Fatalf("Expected %d, got %d", http.StatusNotFound, w.Code)
		}
		if got := strings.TrimSpace(w.Body.String()); got != "URL not found" {
			t.Errorf("Expected 'URL not found', got %q", got)
		}
	})

	t.Run("OperationalError", func(t *testing.T) {
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "abc")
		svc.updateErr = errors.New("db down")

		w := put(h, "abc", `{"long_url": "https://example.org"}`)

		if w.Code != http.StatusInternalServerError {
			t.Fatalf("Expected %d, got %d", http.StatusInternalServerError, w.Code)
		}
		if strings.Contains(w.Body.String(), "db down") {
			t.Errorf("Internal error details must not leak into the response: %q", w.Body.String())
		}
	})
}

// TestEditRoutesBasicAuth wires the real router with Basic Auth enabled and verifies the
// authentication boundary of the edit routes (plan task T-12).
func TestEditRoutesBasicAuth(t *testing.T) {
	const user, pass = "admin", "s3cret"

	newRouter := func(t *testing.T, username, password string) (http.Handler, *MockURLService) {
		t.Helper()
		h, svc := setupTestHandler(t)
		svc.ShortenURL("https://example.com", "abc")
		r := chi.NewRouter()
		h.SetupRoutes(r, username, password)
		return r, svc
	}

	do := func(r http.Handler, method, target, body, contentType string, auth func(*http.Request)) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if auth != nil {
			auth(req)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	form := url.Values{"long_url": {"https://updated.example.org"}}.Encode()
	const formType = "application/x-www-form-urlencoded"
	const jsonType = "application/json"
	const jsonBody = `{"long_url": "https://updated.example.org"}`

	routes := []struct {
		name        string
		method      string
		target      string
		body        string
		contentType string
		wantStatus  int
		mutates     bool
	}{
		{"EditPage", http.MethodGet, "/urls/abc/edit", "", "", http.StatusOK, false},
		{"EditSubmit", http.MethodPost, "/urls/abc/edit", form, formType, http.StatusSeeOther, true},
		{"APIUpdate", http.MethodPut, "/api/url/abc", jsonBody, jsonType, http.StatusNoContent, true},
	}

	for _, rt := range routes {
		t.Run(rt.name+"_NoCredentials", func(t *testing.T) {
			r, svc := newRouter(t, user, pass)

			w := do(r, rt.method, rt.target, rt.body, rt.contentType, nil)

			if w.Code != http.StatusUnauthorized {
				t.Fatalf("Expected %d, got %d", http.StatusUnauthorized, w.Code)
			}
			if w.Header().Get("WWW-Authenticate") == "" {
				t.Errorf("Expected WWW-Authenticate header on 401")
			}
			if len(svc.updateCalls) != 0 {
				t.Errorf("Unauthenticated request must not reach the service, got %v", svc.updateCalls)
			}
			if got := svc.urls["abc"].LongURL; got != "https://example.com" {
				t.Errorf("Unauthenticated request changed the destination to '%s'", got)
			}
		})

		t.Run(rt.name+"_WrongCredentials", func(t *testing.T) {
			r, svc := newRouter(t, user, pass)

			w := do(r, rt.method, rt.target, rt.body, rt.contentType, func(req *http.Request) {
				req.SetBasicAuth(user, "wrong")
			})

			if w.Code != http.StatusUnauthorized {
				t.Fatalf("Expected %d, got %d", http.StatusUnauthorized, w.Code)
			}
			if len(svc.updateCalls) != 0 {
				t.Errorf("Request with wrong credentials must not reach the service, got %v", svc.updateCalls)
			}
		})

		t.Run(rt.name+"_ValidCredentials", func(t *testing.T) {
			r, svc := newRouter(t, user, pass)

			w := do(r, rt.method, rt.target, rt.body, rt.contentType, func(req *http.Request) {
				req.SetBasicAuth(user, pass)
			})

			if w.Code != rt.wantStatus {
				t.Fatalf("Expected %d, got %d (body %q)", rt.wantStatus, w.Code, w.Body.String())
			}
			if rt.mutates {
				if got := svc.urls["abc"].LongURL; got != "https://updated.example.org" {
					t.Errorf("Expected destination to be updated, got '%s'", got)
				}
			}
		})

		t.Run(rt.name+"_AuthDisabled", func(t *testing.T) {
			r, _ := newRouter(t, "", "")

			w := do(r, rt.method, rt.target, rt.body, rt.contentType, nil)

			if w.Code != rt.wantStatus {
				t.Errorf("Expected %d without auth configured, got %d", rt.wantStatus, w.Code)
			}
		})
	}

	t.Run("PublicRedirectStaysOpenAndFollowsUpdate", func(t *testing.T) {
		r, _ := newRouter(t, user, pass)

		w := do(r, http.MethodGet, "/abc", "", "", nil)
		if w.Code != http.StatusFound {
			t.Fatalf("Expected public redirect %d, got %d", http.StatusFound, w.Code)
		}
		if loc := w.Header().Get("Location"); loc != "https://example.com" {
			t.Errorf("Expected Location 'https://example.com', got '%s'", loc)
		}

		w = do(r, http.MethodPut, "/api/url/abc", jsonBody, jsonType, func(req *http.Request) {
			req.SetBasicAuth(user, pass)
		})
		if w.Code != http.StatusNoContent {
			t.Fatalf("Expected authenticated update %d, got %d", http.StatusNoContent, w.Code)
		}

		w = do(r, http.MethodGet, "/abc", "", "", nil)
		if w.Code != http.StatusFound {
			t.Fatalf("Expected public redirect %d after update, got %d", http.StatusFound, w.Code)
		}
		if loc := w.Header().Get("Location"); loc != "https://updated.example.org" {
			t.Errorf("Expected Location to follow the update, got '%s'", loc)
		}
	})
}
