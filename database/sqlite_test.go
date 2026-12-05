package database

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/mstgnz/self-hosted-url-shortener/model"
)

func setupTestDB(t *testing.T) (*Database, func()) {
	// Create a temporary database file
	tmpFile, err := os.CreateTemp("", "test-*.db")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	tmpFile.Close()

	// Open the database
	db, err := New(tmpFile.Name())
	if err != nil {
		os.Remove(tmpFile.Name())
		t.Fatalf("Failed to open database: %v", err)
	}

	// Return cleanup function
	cleanup := func() {
		db.Close()
		os.Remove(tmpFile.Name())
	}

	return db, cleanup
}

func TestNew(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	if db == nil {
		t.Fatal("Expected database to be created, got nil")
	}
}

func TestSaveAndGetURL(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Create a URL
	url := &model.URL{
		ShortCode: "test",
		LongURL:   "https://example.com",
		CreatedAt: time.Now(),
		Clicks:    0,
	}

	// Save the URL
	err := db.SaveURL(url)
	if err != nil {
		t.Fatalf("Failed to save URL: %v", err)
	}
	if url.ID == 0 {
		t.Errorf("Expected URL ID to be set, got 0")
	}

	// Get the URL
	retrievedURL, err := db.GetURLByShortCode("test")
	if err != nil {
		t.Fatalf("Failed to get URL: %v", err)
	}
	if retrievedURL == nil {
		t.Fatalf("Expected URL to be returned, got nil")
	}
	if retrievedURL.LongURL != "https://example.com" {
		t.Errorf("Expected long URL to be 'https://example.com', got '%s'", retrievedURL.LongURL)
	}
	if retrievedURL.ShortCode != "test" {
		t.Errorf("Expected short code to be 'test', got '%s'", retrievedURL.ShortCode)
	}
	if retrievedURL.Clicks != 0 {
		t.Errorf("Expected clicks to be 0, got %d", retrievedURL.Clicks)
	}

	// Get non-existent URL
	retrievedURL, err = db.GetURLByShortCode("nonexistent")
	if err != nil {
		t.Fatalf("Failed to get URL: %v", err)
	}
	if retrievedURL != nil {
		t.Errorf("Expected URL to be nil for non-existent code, got %+v", retrievedURL)
	}
}

func TestIncrementClicks(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Create a URL
	url := &model.URL{
		ShortCode: "test",
		LongURL:   "https://example.com",
		CreatedAt: time.Now(),
		Clicks:    0,
	}

	// Save the URL
	err := db.SaveURL(url)
	if err != nil {
		t.Fatalf("Failed to save URL: %v", err)
	}

	// Increment clicks
	err = db.IncrementClicks("test")
	if err != nil {
		t.Fatalf("Failed to increment clicks: %v", err)
	}

	// Verify clicks were incremented
	retrievedURL, err := db.GetURLByShortCode("test")
	if err != nil {
		t.Fatalf("Failed to get URL: %v", err)
	}
	if retrievedURL.Clicks != 1 {
		t.Errorf("Expected clicks to be 1, got %d", retrievedURL.Clicks)
	}

	// Increment clicks again
	err = db.IncrementClicks("test")
	if err != nil {
		t.Fatalf("Failed to increment clicks: %v", err)
	}

	// Verify clicks were incremented again
	retrievedURL, err = db.GetURLByShortCode("test")
	if err != nil {
		t.Fatalf("Failed to get URL: %v", err)
	}
	if retrievedURL.Clicks != 2 {
		t.Errorf("Expected clicks to be 2, got %d", retrievedURL.Clicks)
	}

	// Increment clicks for non-existent URL should return an error
	err = db.IncrementClicks("nonexistent")
	if err == nil {
		t.Errorf("Expected error when incrementing clicks for non-existent URL, got nil")
	}
}

func TestListURLs(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Create some URLs
	url1 := &model.URL{
		ShortCode: "test1",
		LongURL:   "https://example.com",
		CreatedAt: time.Now(),
		Clicks:    0,
	}
	url2 := &model.URL{
		ShortCode: "test2",
		LongURL:   "https://example.org",
		CreatedAt: time.Now(),
		Clicks:    0,
	}

	// Save the URLs
	err := db.SaveURL(url1)
	if err != nil {
		t.Fatalf("Failed to save URL: %v", err)
	}
	err = db.SaveURL(url2)
	if err != nil {
		t.Fatalf("Failed to save URL: %v", err)
	}

	// List URLs
	urls, err := db.ListURLs()
	if err != nil {
		t.Fatalf("Failed to list URLs: %v", err)
	}
	if len(urls) != 2 {
		t.Errorf("Expected 2 URLs, got %d", len(urls))
	}
}

func TestDeleteURL(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	// Create a URL
	url := &model.URL{
		ShortCode: "test",
		LongURL:   "https://example.com",
		CreatedAt: time.Now(),
		Clicks:    0,
	}

	// Save the URL
	err := db.SaveURL(url)
	if err != nil {
		t.Fatalf("Failed to save URL: %v", err)
	}

	// Delete the URL
	err = db.DeleteURL("test")
	if err != nil {
		t.Fatalf("Failed to delete URL: %v", err)
	}

	// Verify it's deleted
	retrievedURL, err := db.GetURLByShortCode("test")
	if err != nil {
		t.Fatalf("Failed to get URL: %v", err)
	}
	if retrievedURL != nil {
		t.Errorf("Expected URL to be nil after deletion, got %+v", retrievedURL)
	}

	// Delete non-existent URL
	err = db.DeleteURL("nonexistent")
	if err != nil {
		t.Errorf("Expected no error when deleting non-existent URL, got %v", err)
	}
}

func TestUpdateURL(t *testing.T) {
	t.Run("UpdatesOnlyLongURL", func(t *testing.T) {
		db, cleanup := setupTestDB(t)
		defer cleanup()

		orig := &model.URL{
			ShortCode: "test",
			LongURL:   "https://example.com",
			CreatedAt: time.Now().UTC().Truncate(time.Second),
			Clicks:    0,
		}
		if err := db.SaveURL(orig); err != nil {
			t.Fatalf("Failed to save URL: %v", err)
		}
		other := &model.URL{ShortCode: "other", LongURL: "https://other.com", CreatedAt: time.Now(), Clicks: 0}
		if err := db.SaveURL(other); err != nil {
			t.Fatalf("Failed to save URL: %v", err)
		}
		for i := 0; i < 3; i++ {
			if err := db.IncrementClicks("test"); err != nil {
				t.Fatalf("Failed to increment clicks: %v", err)
			}
		}
		before, err := db.GetURLByShortCode("test")
		if err != nil || before == nil {
			t.Fatalf("Failed to get URL: %v", err)
		}

		if err := db.UpdateURL("test", "https://updated.example.org/path?q=1"); err != nil {
			t.Fatalf("Failed to update URL: %v", err)
		}

		after, err := db.GetURLByShortCode("test")
		if err != nil || after == nil {
			t.Fatalf("Failed to get URL after update: %v", err)
		}
		if after.LongURL != "https://updated.example.org/path?q=1" {
			t.Errorf("Expected long URL to be updated, got '%s'", after.LongURL)
		}
		if after.ID != before.ID {
			t.Errorf("Expected ID %d to be preserved, got %d", before.ID, after.ID)
		}
		if after.ShortCode != before.ShortCode {
			t.Errorf("Expected short code '%s' to be preserved, got '%s'", before.ShortCode, after.ShortCode)
		}
		if !after.CreatedAt.Equal(before.CreatedAt) {
			t.Errorf("Expected created_at %v to be preserved, got %v", before.CreatedAt, after.CreatedAt)
		}
		if after.Clicks != 3 {
			t.Errorf("Expected clicks to be preserved as 3, got %d", after.Clicks)
		}

		// Other rows must not be touched
		untouched, err := db.GetURLByShortCode("other")
		if err != nil || untouched == nil {
			t.Fatalf("Failed to get other URL: %v", err)
		}
		if untouched.LongURL != "https://other.com" {
			t.Errorf("Expected other URL to be unchanged, got '%s'", untouched.LongURL)
		}
	})

	t.Run("MissingCodeReturnsNotFound", func(t *testing.T) {
		db, cleanup := setupTestDB(t)
		defer cleanup()

		err := db.UpdateURL("nonexistent", "https://example.com")
		if err == nil {
			t.Fatal("Expected error for missing code, got nil")
		}
		var notFound *model.ErrURLNotFound
		if !errors.As(err, &notFound) {
			t.Fatalf("Expected *model.ErrURLNotFound, got %T: %v", err, err)
		}
		if notFound.Code != "nonexistent" {
			t.Errorf("Expected error code 'nonexistent', got '%s'", notFound.Code)
		}

		// A failed update must not create a row
		got, err := db.GetURLByShortCode("nonexistent")
		if err != nil {
			t.Fatalf("Failed to get URL: %v", err)
		}
		if got != nil {
			t.Errorf("Expected no row for missing code, got %+v", got)
		}
	})

	t.Run("SameValueUpdateSucceeds", func(t *testing.T) {
		db, cleanup := setupTestDB(t)
		defer cleanup()

		if err := db.SaveURL(&model.URL{ShortCode: "same", LongURL: "https://example.com", CreatedAt: time.Now()}); err != nil {
			t.Fatalf("Failed to save URL: %v", err)
		}

		if err := db.UpdateURL("same", "https://example.com"); err != nil {
			t.Fatalf("Expected same-value update to succeed, got %v", err)
		}

		got, err := db.GetURLByShortCode("same")
		if err != nil || got == nil {
			t.Fatalf("Failed to get URL: %v", err)
		}
		if got.LongURL != "https://example.com" {
			t.Errorf("Expected long URL unchanged, got '%s'", got.LongURL)
		}
	})

	t.Run("SQLSpecialCharactersAreParameterized", func(t *testing.T) {
		db, cleanup := setupTestDB(t)
		defer cleanup()

		if err := db.SaveURL(&model.URL{ShortCode: "a", LongURL: "https://a.com", CreatedAt: time.Now()}); err != nil {
			t.Fatalf("Failed to save URL: %v", err)
		}
		if err := db.SaveURL(&model.URL{ShortCode: "b", LongURL: "https://b.com", CreatedAt: time.Now()}); err != nil {
			t.Fatalf("Failed to save URL: %v", err)
		}

		payload := "https://x.com/'; UPDATE urls SET long_url='pwned'; --"
		if err := db.UpdateURL("a", payload); err != nil {
			t.Fatalf("Failed to update URL: %v", err)
		}

		a, _ := db.GetURLByShortCode("a")
		b, _ := db.GetURLByShortCode("b")
		if a == nil || a.LongURL != payload {
			t.Errorf("Expected payload to be stored verbatim, got %+v", a)
		}
		if b == nil || b.LongURL != "https://b.com" {
			t.Errorf("Expected URL b unchanged, got %+v", b)
		}
	})
}
