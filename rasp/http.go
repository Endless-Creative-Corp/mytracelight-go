package rasp

import (
	"bytes"
	"io"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
)

// BlockResponse is the JSON body sent to blocked clients.
func BlockResponse(requestID string) []byte {
	b := make([]byte, 0, 96+len(requestID))
	b = append(b, `{"error":"request blocked by application security policy","request_id":`...)
	b = strconv.AppendQuote(b, requestID)
	return append(b, '}')
}

// RequestIDHeader carries the request id of blocked responses.
const RequestIDHeader = "X-MyTraceLight-Request-Id"

// WriteBlocked writes the block response for a sink error (see IsBlocked) and reports whether it did.
func WriteBlocked(w http.ResponseWriter, err error) bool {
	d, ok := IsBlocked(err)
	if !ok {
		return false
	}
	writeBlocked(w, Default().BlockStatus(), d.EventID)
	return true
}

func writeBlocked(w http.ResponseWriter, status int, id string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set(RequestIDHeader, id)
	w.WriteHeader(status)
	_, _ = w.Write(BlockResponse(id))
}

// ParseClientIP returns the client address from the remote address, or from the first entry of header
// value hv when the agent is configured with a ClientIPHeader.
func ParseClientIP(remoteAddr, hv string) netip.Addr {
	if hv != "" {
		first, _, _ := strings.Cut(hv, ",")
		if ip, err := netip.ParseAddr(strings.TrimSpace(first)); err == nil {
			return ip.Unmap()
		}
	}
	if ap, err := netip.ParseAddrPort(remoteAddr); err == nil {
		return ap.Addr().Unmap()
	}
	if ip, err := netip.ParseAddr(remoteAddr); err == nil {
		return ip.Unmap()
	}
	return netip.Addr{}
}

// InspectsBody reports whether a body of this content type is inspected.
func InspectsBody(contentType string) bool {
	ct, _, _ := strings.Cut(contentType, ";")
	ct = strings.TrimSpace(ct)
	return ct == "" || hasPrefixFold(ct, "application/json") || hasSuffixFold(ct, "+json") ||
		hasPrefixFold(ct, "application/x-www-form-urlencoded") || hasPrefixFold(ct, "multipart/form-data") || hasPrefixFold(ct, "text/") ||
		hasSuffixFold(ct, "/xml") || hasSuffixFold(ct, "+xml") || hasPrefixFold(ct, "application/graphql")
}

var bodyPool = sync.Pool{New: func() any { b := make([]byte, 0, 4096); return &b }}

type replayBody struct {
	io.Reader
	io.Closer
}

// Middleware is the net/http middleware of the default Agent. Place it inside the MyTraceLight handler
// (mytracelighthttp) so detections carry the request's hub and trace:
//
//	handler := mytracelighthttp.New(mytracelighthttp.Options{}).Handle(rasp.Middleware(mux))
func Middleware(next http.Handler) http.Handler { return Default().Handler(next) }

// Handler is the net/http middleware of a.
func (a *Agent) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var hv string
		if h := a.ClientIPHeader(); h != "" {
			hv = req.Header.Get(h)
		}
		raw := req.RequestURI
		if raw == "" || raw[0] != '/' {
			raw = req.URL.EscapedPath()
		}
		path, _, _ := strings.Cut(raw, "?")
		r := a.Begin(req.Method, path, ParseClientIP(req.RemoteAddr, hv))
		if r == nil {
			next.ServeHTTP(w, req)
			return
		}
		defer r.Release()
		r.InspectPath(path)
		r.InspectQuery(req.URL.RawQuery)
		for k, vs := range req.Header {
			if k == "Cookie" {
				for _, v := range vs {
					r.InspectCookies(v)
				}
				continue
			}
			for _, v := range vs {
				r.InspectHeader(k, v)
			}
		}
		var buf *[]byte
		if req.Body != nil && req.Body != http.NoBody && req.ContentLength != 0 && r.st.maxBody >= 0 {
			ct := req.Header.Get("Content-Type")
			if InspectsBody(ct) {
				buf = bodyPool.Get().(*[]byte)
				b := (*buf)[:0]
				for len(b) < r.st.maxBody {
					if len(b) == cap(b) {
						b = append(b, 0)[:len(b)]
					}
					n, err := req.Body.Read(b[len(b):min(cap(b), r.st.maxBody)])
					b = b[:len(b)+n]
					if err != nil {
						break
					}
				}
				*buf = b
				req.Body = replayBody{Reader: io.MultiReader(bytes.NewReader(b), req.Body), Closer: req.Body}
				r.InspectBody(ct, b)
			}
		}
		if buf != nil {
			defer func() {
				if cap(*buf) <= 1<<20 {
					bodyPool.Put(buf)
				}
			}()
		}
		if d := r.Evaluate(req.Context()); d != nil {
			writeBlocked(w, a.BlockStatus(), d.EventID)
			return
		}
		next.ServeHTTP(w, req.WithContext(r.Context(req.Context())))
	})
}
