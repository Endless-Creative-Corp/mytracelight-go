package mytracelightfiber

import (
	"bytes"
	"io"
	"net/netip"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/utils"
	"github.com/valyala/fasthttp"

	"github.com/enrichoalkalas01/mytracelight-go/rasp"
)

// RASP returns the runtime application self-protection middleware (see package rasp) for agent, or for
// rasp.Default() when agent is nil. Register it after New so detections carry the request's hub and trace:
//
//	app.Use(mytracelightfiber.New(mytracelightfiber.Options{}))
//	app.Use(mytracelightfiber.RASP(nil))
//
// Blocked requests get the agent's block status (403) with a JSON body holding the request id. Handlers
// pass c.UserContext() to the sink helpers (database/sql wrapper, rasp.Command, rasp.Open, rasp.Transport);
// a handler error matching rasp.ErrBlocked is turned into the same block response.
func RASP(agent *rasp.Agent) fiber.Handler {
	return func(c *fiber.Ctx) error {
		a := agent
		if a == nil {
			a = rasp.Default()
		}
		req := c.Request()
		path, query, _ := strings.Cut(utils.UnsafeString(req.RequestURI()), "?")

		var ip netip.Addr
		if h := a.ClientIPHeader(); h != "" {
			ip = rasp.ParseClientIP("", c.Get(h))
		}
		if !ip.IsValid() {
			if addr, ok := netip.AddrFromSlice(c.Context().RemoteIP()); ok {
				ip = addr.Unmap()
			}
		}

		r := a.Begin(c.Method(), path, ip)
		if r == nil {
			return c.Next()
		}
		defer r.Release()
		r.InspectPath(path)
		r.InspectQuery(query)
		req.Header.VisitAll(func(k, v []byte) { //nolint:staticcheck // VisitAll is kept for older fasthttp versions supported by fiber v2.
			key := utils.UnsafeString(k)
			if strings.EqualFold(key, fiber.HeaderCookie) {
				r.InspectCookies(utils.UnsafeString(v))
				return
			}
			r.InspectHeader(key, utils.UnsafeString(v))
		})
		if ct := utils.UnsafeString(req.Header.ContentType()); rasp.InspectsBody(ct) && a.MaxBodyBytes() >= 0 {
			if req.IsBodyStream() {
				inspectStream(r, req, ct, a.MaxBodyBytes())
			} else if body := req.Body(); len(body) > 0 {
				r.InspectBody(ct, body)
			}
		}

		ctx := c.UserContext()
		if d := r.Evaluate(ctx); d != nil {
			return sendBlocked(c, a, d.EventID)
		}
		c.SetUserContext(r.Context(ctx))
		err := c.Next()
		c.SetUserContext(ctx)
		if d, ok := rasp.IsBlocked(err); ok {
			return sendBlocked(c, a, d.EventID)
		}
		return err
	}
}

func sendBlocked(c *fiber.Ctx, a *rasp.Agent, id string) error {
	c.Set(rasp.RequestIDHeader, id)
	c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	return c.Status(a.BlockStatus()).Send(rasp.BlockResponse(id))
}

// inspectStream inspects the first max bytes of a streamed body (StreamRequestBody) and puts them back in
// front of the rest of the stream, so large uploads are not read into memory.
func inspectStream(r *rasp.Request, req *fasthttp.Request, ct string, max int) {
	stream := req.BodyStream()
	if stream == nil {
		return
	}
	if cl := req.Header.ContentLength(); cl >= 0 && cl < max {
		max = cl
	}
	prefix := make([]byte, max)
	n, err := io.ReadFull(stream, prefix)
	prefix = prefix[:n]
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		req.SetBodyStream(bytes.NewReader(prefix), n)
	} else {
		req.SetBodyStream(io.MultiReader(bytes.NewReader(prefix), stream), req.Header.ContentLength())
	}
	r.InspectBody(ct, prefix)
}
