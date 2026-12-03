package service

import (
	"errors"
	"os"
	"testing"

	"github.com/mstgnz/self-hosted-url-shortener/database"
	"github.com/mstgnz/self-hosted-url-shortener/model"
)

// MockDatabase implements the database interface for testing
type MockDatabase struct {
	urls map[string]*model.URL
	id   int64

	// updateErr, when set, is returned by UpdateURL without touching state
	updateErr error
	// updateCalls records every UpdateURL invocation (code, destination)
	updateCalls [][2]string
}

// NewMockDatabase creates a new mock database
func NewMockDatabase() *MockDatabase {
	return &MockDatabase{
		urls: make(map[string]*model.URL),
		id:   1,
	}
}

// SaveURL saves a URL to the mock database
func (m *MockDatabase) SaveURL(url *model.URL) error {
	url.ID = m.id
	m.id++
	m.urls[url.ShortCode] = url
	return nil
}

// GetURLByShortCode retrieves a URL by its short code
func (m *MockDatabase) GetURLByShortCode(shortCode string) (*model.URL, error) {
	url, exists := m.urls[shortCode]
	if !exists {
		return nil, nil
	}
	return url, nil
}

// IncrementClicks increments the click count for a URL
func (m *MockDatabase) IncrementClicks(shortCode string) error {
	url, exists := m.urls[shortCode]
	if !exists {
		return os.ErrNotExist
	}
	url.Clicks++
	return nil
}

// ListURLs returns all URLs in the mock database
func (m *MockDatabase) ListURLs() ([]*model.URL, error) {
	urls := make([]*model.URL, 0, len(m.urls))
	for _, url := range m.urls {
		urls = append(urls, url)
	}
	return urls, nil
}

// DeleteURL deletes a URL from the mock database
func (m *MockDatabase) DeleteURL(shortCode string) error {
	delete(m.urls, shortCode)
	return nil
}

// UpdateURL updates a URL in the mock database
func (m *MockDatabase) UpdateURL(shortCode, longURL string) error {
	m.updateCalls = append(m.updateCalls, [2]string{shortCode, longURL})
	if m.updateErr != nil {
		return m.updateErr
	}
	u, ok := m.urls[shortCode]
	if !ok {
		return &model.ErrURLNotFound{Code: shortCode}
	}
	u.LongURL = longURL
	return nil
}

// Close is a no-op for the mock database
func (m *MockDatabase) Close() error {
	return nil
}

// Ensure MockDatabase implements database.Database interface
var _ database.DatabaseInterface = (*MockDatabase)(nil)

func TestShortenURL(t *testing.T) {
	mockDB := NewMockDatabase()
	service := New(mockDB)

	// Test with custom code
	url, err := service.ShortenURL("https://example.com", "custom")
	if err != nil {
		t.Fatalf("Failed to shorten URL: %v", err)
	}
	if url.LongURL != "https://example.com" {
		t.Errorf("Expected long URL to be 'https://example.com', got '%s'", url.LongURL)
	}
	if url.ShortCode != "custom" {
		t.Errorf("Expected short code to be 'custom', got '%s'", url.ShortCode)
	}
	if url.Clicks != 0 {
		t.Errorf("Expected clicks to be 0, got %d", url.Clicks)
	}

	// Test without custom code
	url, err = service.ShortenURL("https://example.org", "")
	if err != nil {
		t.Fatalf("Failed to shorten URL: %v", err)
	}
	if url.LongURL != "https://example.org" {
		t.Errorf("Expected long URL to be 'https://example.org', got '%s'", url.LongURL)
	}
	if url.ShortCode == "" {
		t.Errorf("Expected short code to be generated, got empty string")
	}
	if url.Clicks != 0 {
		t.Errorf("Expected clicks to be 0, got %d", url.Clicks)
	}

	// Test duplicate custom code
	_, err = service.ShortenURL("https://example.net", "custom")
	if err == nil {
		t.Errorf("Expected error for duplicate custom code, got nil")
	}

	// Test URL auto-prefix
	url, err = service.ShortenURL("example.com", "noproto")
	if err != nil {
		t.Fatalf("Expected auto-prefix to succeed: %v", err)
	}
	if url.LongURL != "https://example.com" {
		t.Errorf("Expected 'https://example.com', got '%s'", url.LongURL)
	}

	// Test invalid URL
	_, err = service.ShortenURL("not a url !!!", "")
	if err == nil {
		t.Errorf("Expected error for invalid URL, got nil")
	}

	// Test reserved custom code
	_, err = service.ShortenURL("https://example.com", "api")
	if err == nil {
		t.Errorf("Expected error for reserved code 'api', got nil")
	}

	// Test custom code with invalid characters
	_, err = service.ShortenURL("https://example.com", "bad code!")
	if err == nil {
		t.Errorf("Expected error for custom code with spaces/special chars, got nil")
	}

	// Test custom code exceeding max length
	longCode := make([]byte, 51)
	for i := range longCode {
		longCode[i] = 'a'
	}
	_, err = service.ShortenURL("https://example.com", string(longCode))
	if err == nil {
		t.Errorf("Expected error for custom code exceeding max length, got nil")
	}
}

func TestGetURL(t *testing.T) {
	mockDB := NewMockDatabase()
	service := New(mockDB)

	// Create a URL
	_, err := service.ShortenURL("https://example.com", "test")
	if err != nil {
		t.Fatalf("Failed to shorten URL: %v", err)
	}

	// Get the URL
	url, err := service.GetURL("test")
	if err != nil {
		t.Fatalf("Failed to get URL: %v", err)
	}
	if url == nil {
		t.Fatalf("Expected URL to be returned, got nil")
	}
	if url.LongURL != "https://example.com" {
		t.Errorf("Expected long URL to be 'https://example.com', got '%s'", url.LongURL)
	}
	if url.ShortCode != "test" {
		t.Errorf("Expected short code to be 'test', got '%s'", url.ShortCode)
	}

	// Get non-existent URL
	url, err = service.GetURL("nonexistent")
	if err != nil {
		t.Fatalf("Failed to get URL: %v", err)
	}
	if url != nil {
		t.Errorf("Expected URL to be nil for non-existent code, got %+v", url)
	}
}

func TestListURLs(t *testing.T) {
	mockDB := NewMockDatabase()
	service := New(mockDB)

	// Create some URLs
	_, err := service.ShortenURL("https://example.com", "test1")
	if err != nil {
		t.Fatalf("Failed to shorten URL: %v", err)
	}
	_, err = service.ShortenURL("https://example.org", "test2")
	if err != nil {
		t.Fatalf("Failed to shorten URL: %v", err)
	}

	// List URLs
	urls, err := service.ListURLs()
	if err != nil {
		t.Fatalf("Failed to list URLs: %v", err)
	}
	if len(urls) != 2 {
		t.Errorf("Expected 2 URLs, got %d", len(urls))
	}
}

func TestDeleteURL(t *testing.T) {
	mockDB := NewMockDatabase()
	service := New(mockDB)

	// Create a URL
	_, err := service.ShortenURL("https://example.com", "test")
	if err != nil {
		t.Fatalf("Failed to shorten URL: %v", err)
	}

	// Delete the URL
	err = service.DeleteURL("test")
	if err != nil {
		t.Fatalf("Failed to delete URL: %v", err)
	}

	// Verify it's deleted
	url, err := service.GetURL("test")
	if err != nil {
		t.Fatalf("Failed to get URL: %v", err)
	}
	if url != nil {
		t.Errorf("Expected URL to be nil after deletion, got %+v", url)
	}
}

func TestRecordClick(t *testing.T) {
	mockDB := NewMockDatabase()
	service := New(mockDB)

	// Create a URL
	_, err := service.ShortenURL("https://example.com", "test")
	if err != nil {
		t.Fatalf("Failed to shorten URL: %v", err)
	}

	// Record a click
	err = service.RecordClick("test")
	if err != nil {
		t.Fatalf("Failed to record click: %v", err)
	}

	// Verify click was recorded
	url, err := service.GetURL("test")
	if err != nil {
		t.Fatalf("Failed to get URL: %v", err)
	}
	if url.Clicks != 1 {
		t.Errorf("Expected clicks to be 1, got %d", url.Clicks)
	}

	// Record another click
	err = service.RecordClick("test")
	if err != nil {
		t.Fatalf("Failed to record click: %v", err)
	}

	// Verify click was recorded
	url, err = service.GetURL("test")
	if err != nil {
		t.Fatalf("Failed to get URL: %v", err)
	}
	if url.Clicks != 2 {
		t.Errorf("Expected clicks to be 2, got %d", url.Clicks)
	}

	// Record click for non-existent URL
	err = service.RecordClick("nonexistent")
	if err == nil {
		t.Errorf("Expected error when recording click for non-existent URL, got nil")
	}
}

func TestGenerateQRCode(t *testing.T) {
	mockDB := NewMockDatabase()
	service := New(mockDB)

	// Generate QR code
	qrCode, err := service.GenerateQRCode("https://example.com")
	if err != nil {
		t.Fatalf("Failed to generate QR code: %v", err)
	}
	if len(qrCode) == 0 {
		t.Errorf("Expected QR code to be generated, got empty byte slice")
	}
}

func TestUpdateURL(t *testing.T) {
	// seed creates a service with one existing URL that has some clicks
	seed := func(t *testing.T) (*URLService, *MockDatabase, *model.URL) {
		t.Helper()
		mockDB := NewMockDatabase()
		svc := New(mockDB)
		created, err := svc.ShortenURL("https://example.com", "abc")
		if err != nil {
			t.Fatalf("Failed to shorten URL: %v", err)
		}
		mockDB.urls["abc"].Clicks = 5
		return svc, mockDB, created
	}

	t.Run("ValidAbsoluteURL", func(t *testing.T) {
		svc, mockDB, _ := seed(t)

		if err := svc.UpdateURL("abc", "https://updated.example.org/page"); err != nil {
			t.Fatalf("Failed to update URL: %v", err)
		}
		if got := mockDB.urls["abc"].LongURL; got != "https://updated.example.org/page" {
			t.Errorf("Expected updated long URL, got '%s'", got)
		}
	})

	t.Run("HTTPSchemeKept", func(t *testing.T) {
		svc, mockDB, _ := seed(t)

		if err := svc.UpdateURL("abc", "http://insecure.example.org"); err != nil {
			t.Fatalf("Failed to update URL: %v", err)
		}
		if got := mockDB.urls["abc"].LongURL; got != "http://insecure.example.org" {
			t.Errorf("Expected http:// scheme to be preserved, got '%s'", got)
		}
	})

	t.Run("SchemeLessIsNormalized", func(t *testing.T) {
		svc, mockDB, _ := seed(t)

		if err := svc.UpdateURL("abc", "example.org"); err != nil {
			t.Fatalf("Failed to update URL: %v", err)
		}
		if got := mockDB.urls["abc"].LongURL; got != "https://example.org" {
			t.Errorf("Expected 'https://example.org', got '%s'", got)
		}
	})

	t.Run("SurroundingWhitespaceTrimmed", func(t *testing.T) {
		svc, mockDB, _ := seed(t)

		if err := svc.UpdateURL("abc", "  example.net  "); err != nil {
			t.Fatalf("Failed to update URL: %v", err)
		}
		if got := mockDB.urls["abc"].LongURL; got != "https://example.net" {
			t.Errorf("Expected 'https://example.net', got '%s'", got)
		}
	})

	invalid := []struct {
		name  string
		input string
	}{
		{"Empty", ""},
		{"WhitespaceOnly", "   "},
		{"NotAURL", "not a url !!!"},
		{"JavascriptScheme", "javascript:alert(1)"},
	}
	for _, tc := range invalid {
		t.Run("Rejects"+tc.name, func(t *testing.T) {
			svc, mockDB, _ := seed(t)

			err := svc.UpdateURL("abc", tc.input)
			if err == nil {
				t.Fatalf("Expected error for input %q, got nil", tc.input)
			}
			var errInvalid *model.ErrInvalidURL
			if !errors.As(err, &errInvalid) {
				t.Errorf("Expected *model.ErrInvalidURL, got %T: %v", err, err)
			}
			if len(mockDB.updateCalls) != 0 {
				t.Errorf("Expected database not to be called, got %v", mockDB.updateCalls)
			}
			if got := mockDB.urls["abc"].LongURL; got != "https://example.com" {
				t.Errorf("Expected destination unchanged, got '%s'", got)
			}
		})
	}

	t.Run("NotFoundPropagated", func(t *testing.T) {
		svc, mockDB, _ := seed(t)

		err := svc.UpdateURL("missing", "https://example.org")
		var errNotFound *model.ErrURLNotFound
		if !errors.As(err, &errNotFound) {
			t.Fatalf("Expected *model.ErrURLNotFound, got %T: %v", err, err)
		}
		if errNotFound.Code != "missing" {
			t.Errorf("Expected code 'missing', got '%s'", errNotFound.Code)
		}
		if _, exists := mockDB.urls["missing"]; exists {
			t.Errorf("Expected no URL to be created for a missing code")
		}
	})

	t.Run("DatabaseErrorPropagated", func(t *testing.T) {
		svc, mockDB, _ := seed(t)
		dbErr := errors.New("db down")
		mockDB.updateErr = dbErr

		err := svc.UpdateURL("abc", "https://example.org")
		if !errors.Is(err, dbErr) {
			t.Errorf("Expected db error to propagate, got %v", err)
		}
		var errInvalid *model.ErrInvalidURL
		var errNotFound *model.ErrURLNotFound
		if errors.As(err, &errInvalid) || errors.As(err, &errNotFound) {
			t.Errorf("Operational error must not be classified as invalid/not-found: %v", err)
		}
	})

	t.Run("NoOtherFieldsMutated", func(t *testing.T) {
		svc, mockDB, created := seed(t)
		before := *mockDB.urls["abc"]

		if err := svc.UpdateURL("abc", "https://updated.example.org"); err != nil {
			t.Fatalf("Failed to update URL: %v", err)
		}

		after := mockDB.urls["abc"]
		if after.ID != before.ID || after.ID != created.ID {
			t.Errorf("Expected ID %d preserved, got %d", before.ID, after.ID)
		}
		if after.ShortCode != "abc" {
			t.Errorf("Expected short code 'abc' preserved, got '%s'", after.ShortCode)
		}
		if !after.CreatedAt.Equal(before.CreatedAt) {
			t.Errorf("Expected created_at preserved")
		}
		if after.Clicks != 5 {
			t.Errorf("Expected clicks preserved as 5, got %d", after.Clicks)
		}
		if len(mockDB.updateCalls) != 1 || mockDB.updateCalls[0] != [2]string{"abc", "https://updated.example.org"} {
			t.Errorf("Expected exactly one UpdateURL call for 'abc', got %v", mockDB.updateCalls)
		}
	})

	t.Run("OtherURLsUntouched", func(t *testing.T) {
		svc, mockDB, _ := seed(t)
		if _, err := svc.ShortenURL("https://other.com", "other"); err != nil {
			t.Fatalf("Failed to shorten URL: %v", err)
		}

		if err := svc.UpdateURL("abc", "https://updated.example.org"); err != nil {
			t.Fatalf("Failed to update URL: %v", err)
		}
		if got := mockDB.urls["other"].LongURL; got != "https://other.com" {
			t.Errorf("Expected other URL unchanged, got '%s'", got)
		}
	})
}
