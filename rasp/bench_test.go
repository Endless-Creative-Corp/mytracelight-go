package rasp

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sort"
	"strings"
	"testing"
	"time"
)

var typicalJSON = []byte(`{"customer":{"name":"Conan O'Brien","email":"conan@example.com","phone":"+62 812-3456-7890"},
"items":[{"sku":"A-100","qty":2,"note":"gift wrap, please"},{"sku":"B-200","qty":1,"note":""}],
"address":"Jl. Sudirman No. 1, Jakarta","coupon":"NEWYEAR2026","comment":"Deliver after 5pm; ring the bell."}`)

// inspectTypical runs the inspection of a typical API request (path, query, headers, cookies, JSON body).
var clientIP = netip.MustParseAddr("203.0.113.10")

func inspectTypical(a *Agent) {
	r := a.Begin("POST", "/api/v1/orders/123/items", clientIP)
	r.InspectPath("/api/v1/orders/123/items")
	r.InspectQuery("page=2&limit=50&sort=-created_at&q=blue%20shirt")
	r.InspectHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36")
	r.InspectHeader("Accept", "application/json")
	r.InspectHeader("Accept-Language", "id-ID,id;q=0.9,en;q=0.8")
	r.InspectHeader("Referer", "https://shop.example.com/cart")
	r.InspectHeader("Authorization", "Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.abc")
	r.InspectCookies("session=4f6b2c9a1e; theme=dark; _ga=GA1.2.123456789.1700000000")
	r.InspectBody("application/json", typicalJSON)
	r.Evaluate(context.Background())
	r.Release()
}

func BenchmarkInspectTypical(b *testing.B) {
	a := New(Config{})
	b.ReportAllocs()
	for b.Loop() {
		inspectTypical(a)
	}
}

func BenchmarkInspectPlainGET(b *testing.B) {
	a := New(Config{})
	b.ReportAllocs()
	for b.Loop() {
		r := a.Begin("GET", "/api/v1/products", netip.Addr{})
		r.InspectPath("/api/v1/products")
		r.InspectQuery("page=2&limit=50&category=shoes")
		r.InspectHeader("Accept", "application/json")
		r.Evaluate(context.Background())
		r.Release()
	}
}

func BenchmarkInspectAttack(b *testing.B) {
	a := New(Config{ReportsPerMinute: -1})
	b.ReportAllocs()
	for b.Loop() {
		r := a.Begin("GET", "/search", netip.Addr{})
		r.InspectQuery("q=1%27%20UNION%20SELECT%20password%20FROM%20users--")
		r.Evaluate(context.Background())
		r.Release()
	}
}

func BenchmarkCheckSQL(b *testing.B) {
	a := New(Config{})
	r := a.Begin("GET", "/t", netip.Addr{})
	r.InspectQuery("name=O%27Brien&q=blue%20shirt&sort=created_at%20desc")
	ctx := r.Context(context.Background())
	q := "SELECT id, name, email FROM customers WHERE name = $1 AND status = 'active' ORDER BY created_at desc LIMIT 50"
	b.ReportAllocs()
	for b.Loop() {
		_ = CheckSQL(ctx, q)
	}
}

func BenchmarkMiddlewareTypical(b *testing.B) {
	a := New(Config{})
	h := a.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.Copy(io.Discard, r.Body) }))
	b.ReportAllocs()
	for b.Loop() {
		req := httptest.NewRequest("POST", "/api/v1/orders/123/items?page=2&q=blue%20shirt", strings.NewReader(string(typicalJSON)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) Chrome/124.0")
		h.ServeHTTP(httptest.NewRecorder(), req)
	}
}

// TestInspectionLatencyP50 guards the latency budget: inspecting a typical request adds < 50µs at p50.
func TestInspectionLatencyP50(t *testing.T) {
	if testing.Short() {
		t.Skip("latency measurement")
	}
	a := New(Config{})
	for i := 0; i < 200; i++ {
		inspectTypical(a)
	}
	// Timers are coarse on some platforms: time batches of 10 requests.
	const n, batch = 101, 200
	d := make([]time.Duration, n)
	for i := range d {
		s := time.Now()
		for j := 0; j < batch; j++ {
			inspectTypical(a)
		}
		d[i] = time.Since(s) / batch
	}
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	p50, p99 := d[n/2], d[n*99/100]
	t.Logf("typical request inspection (batches of %d): p50=%v p99=%v", batch, p50, p99)
	if p50 > 50*time.Microsecond {
		t.Errorf("p50 %v exceeds the 50µs budget", p50)
	}
}

func TestTypicalRequestDoesNotAllocate(t *testing.T) {
	a := New(Config{})
	inspectTypical(a)
	if allocs := testing.AllocsPerRun(500, func() { inspectTypical(a) }); allocs > 0 {
		t.Errorf("typical request inspection allocates %.1f times", allocs)
	}
}

func TestPlainRequestDoesNotAllocate(t *testing.T) {
	a := New(Config{})
	allocs := testing.AllocsPerRun(1000, func() {
		r := a.Begin("GET", "/api/v1/products/42", netip.Addr{})
		r.InspectPath("/api/v1/products/42")
		r.InspectQuery("page=2&limit=50&category=shoes")
		r.InspectHeader("Accept", "application/json")
		r.InspectHeader("Accept-Encoding", "gzip, deflate")
		r.Evaluate(context.Background())
		r.Release()
	})
	if allocs > 0 {
		t.Errorf("plain request inspection allocates %.1f times", allocs)
	}
}
