package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gbootcms/core/db"

	"github.com/gin-gonic/gin"
)

func setupHTMLCacheRouter(renderCounter *atomic.Int64, bodyFn func(id string) string, tagsFn func(id string) []string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(HTMLCache())
	r.GET("/content/:id", func(c *gin.Context) {
		n := renderCounter.Add(1)
		id := c.Param("id")
		if tagsFn != nil {
			c.Set("cache_tags", tagsFn(id))
		}
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.String(http.StatusOK, fmt.Sprintf("%s#%d", bodyFn(id), n))
	})
	r.POST("/content/:id", func(c *gin.Context) {
		renderCounter.Add(1)
		c.String(http.StatusOK, "post-ok")
	})
	return r
}

func TestHTMLCache_TagInvalidationAndOverwrite(t *testing.T) {
	db.ClearConfigCache()
	SetCacheRuntimeDir(t.TempDir())
	ClearHTMLCache()
	t.Cleanup(ClearHTMLCache)

	var renders atomic.Int64
	versionText := "v1"
	r := setupHTMLCacheRouter(
		&renders,
		func(id string) string { return "page-" + id + "-" + versionText },
		func(id string) []string { return []string{"content:" + id, "content:list"} },
	)

	// 1. First request -> MISS
	req1 := httptest.NewRequest("GET", "/content/37", nil)
	req1.Host = "example.com"
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	if w1.Header().Get("X-Cache") != "MISS" || !strings.HasPrefix(w1.Body.String(), "page-37-v1#") {
		t.Fatalf("req1 unexpected: xcache=%s body=%s", w1.Header().Get("X-Cache"), w1.Body.String())
	}

	// Populate article 99 as well
	req99 := httptest.NewRequest("GET", "/content/99", nil)
	req99.Host = "example.com"
	w99 := httptest.NewRecorder()
	r.ServeHTTP(w99, req99)

	// 2. Second request for 37 -> HIT-MEM
	req2 := httptest.NewRequest("GET", "/content/37", nil)
	req2.Host = "example.com"
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Header().Get("X-Cache") != "HIT-MEM" || w2.Body.String() != w1.Body.String() {
		t.Fatalf("req2 unexpected: xcache=%s body=%s", w2.Header().Get("X-Cache"), w2.Body.String())
	}

	// 3. Gzip request -> HIT-MEM-GZ
	reqGz := httptest.NewRequest("GET", "/content/37", nil)
	reqGz.Host = "example.com"
	reqGz.Header.Set("Accept-Encoding", "gzip, br")
	wGz := httptest.NewRecorder()
	r.ServeHTTP(wGz, reqGz)
	if wGz.Header().Get("X-Cache") != "HIT-MEM-GZ" || wGz.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("gzip hit unexpected: xcache=%s encoding=%s", wGz.Header().Get("X-Cache"), wGz.Header().Get("Content-Encoding"))
	}

	// 4. Invalidate only content:37 -> 37 must MISS and overwrite, 99 must remain HIT-MEM
	versionText = "v2"
	InvalidateTag("content:37")

	req99Hit := httptest.NewRequest("GET", "/content/99", nil)
	req99Hit.Host = "example.com"
	w99Hit := httptest.NewRecorder()
	r.ServeHTTP(w99Hit, req99Hit)
	if w99Hit.Header().Get("X-Cache") != "HIT-MEM" {
		t.Fatalf("article 99 should stay cached, got %s", w99Hit.Header().Get("X-Cache"))
	}

	req3 := httptest.NewRequest("GET", "/content/37", nil)
	req3.Host = "example.com"
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	if w3.Header().Get("X-Cache") != "MISS" || !strings.HasPrefix(w3.Body.String(), "page-37-v2#") {
		t.Fatalf("req3 after invalidate unexpected: xcache=%s body=%s", w3.Header().Get("X-Cache"), w3.Body.String())
	}

	// Verify Swap overwrote existing key cleanly
	storeMemCacheEntry("swap-test-key", memCacheEntry{
		content:    []byte("old"),
		expireAt:   time.Now().Add(time.Minute).Unix(),
		staleUntil: time.Now().Add(2 * time.Minute).Unix(),
	})
	beforeCount := memCacheCount.Load()
	storeMemCacheEntry("swap-test-key", memCacheEntry{
		content:    []byte("new"),
		expireAt:   time.Now().Add(time.Minute).Unix(),
		staleUntil: time.Now().Add(2 * time.Minute).Unix(),
	})
	if memCacheCount.Load() != beforeCount {
		t.Fatalf("Swap overwrite changed memCacheCount: before=%d after=%d", beforeCount, memCacheCount.Load())
	}
	v, _ := memCache.Load("swap-test-key")
	if string(v.(memCacheEntry).content) != "new" {
		t.Fatalf("Swap did not overwrite existing entry, got %q", string(v.(memCacheEntry).content))
	}
}

func TestHTMLCache_BypassRules(t *testing.T) {
	ClearHTMLCache()
	t.Cleanup(ClearHTMLCache)

	var renders atomic.Int64
	r := setupHTMLCacheRouter(&renders, func(id string) string { return "ok" }, nil)

	for _, url := range []string{"/content/1?p=2", "/content/1?s=abc"} {
		req := httptest.NewRequest("GET", url, nil)
		req.Host = "example.com"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Header().Get("X-Cache") != "" {
			t.Fatalf("expected bypass for %s, got X-Cache=%s", url, w.Header().Get("X-Cache"))
		}
	}

	postReq := httptest.NewRequest("POST", "/content/1", nil)
	postReq.Host = "example.com"
	wPost := httptest.NewRecorder()
	r.ServeHTTP(wPost, postReq)
	if wPost.Header().Get("X-Cache") != "" || wPost.Body.String() != "post-ok" {
		t.Fatalf("expected POST bypass, got X-Cache=%s body=%s", wPost.Header().Get("X-Cache"), wPost.Body.String())
	}
}

func BenchmarkHTMLCache_Hit(b *testing.B) {
	ClearHTMLCache()
	b.Cleanup(ClearHTMLCache)

	var renders atomic.Int64
	htmlPayload := strings.Repeat("<p>Gbootcms high performance SSR benchmark content block.</p>", 64)
	r := setupHTMLCacheRouter(&renders, func(id string) string { return htmlPayload }, nil)

	warmReq := httptest.NewRequest("GET", "/content/1", nil)
	warmReq.Host = "example.com"
	r.ServeHTTP(httptest.NewRecorder(), warmReq)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest("GET", "/content/1", nil)
		req.Host = "example.com"
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			b.Fatalf("unexpected status %d", w.Code)
		}
	}
}

func BenchmarkHTMLCache_HitGzip(b *testing.B) {
	ClearHTMLCache()
	b.Cleanup(ClearHTMLCache)

	var renders atomic.Int64
	htmlPayload := strings.Repeat("<p>Gbootcms high performance SSR benchmark content block.</p>", 64)
	r := setupHTMLCacheRouter(&renders, func(id string) string { return htmlPayload }, nil)

	warmReq := httptest.NewRequest("GET", "/content/1", nil)
	warmReq.Host = "example.com"
	r.ServeHTTP(httptest.NewRecorder(), warmReq)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest("GET", "/content/1", nil)
		req.Host = "example.com"
		req.Header.Set("Accept-Encoding", "gzip")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			b.Fatalf("unexpected status %d", w.Code)
		}
	}
}
