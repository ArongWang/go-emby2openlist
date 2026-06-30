package cache

import (
	"testing"
	"time"
)

func TestRedirectCachePutGet(t *testing.T) {
	key := "test-redirect-key"
	expired := time.Now().Add(time.Minute).UnixMilli()
	putRedirectCache(key, 302, "https://example.com/video.mp4", expired)

	entry, ok := getRedirectCache(key)
	if !ok {
		t.Fatal("expected cache hit")
	}
	if entry.location != "https://example.com/video.mp4" {
		t.Fatalf("location = %q", entry.location)
	}
	if entry.code != 302 {
		t.Fatalf("code = %d", entry.code)
	}
}
