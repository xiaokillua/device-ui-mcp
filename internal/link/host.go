package link

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/xiaokillua/device-ui-mcp/internal/state"
)

func Bearer(header http.Header) string {
	if len(header.Values("Authorization")) != 1 {
		return ""
	}
	token, ok := strings.CutPrefix(header.Get("Authorization"), "Bearer ")
	if !ok || len(token) > 160 {
		return ""
	}
	return token
}

func handler(s state.Store, bind string, mcpHandler http.Handler) http.Handler {
	capacity := make(chan struct{}, 12)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || !private(host.Addr()) || r.Host != bind || len(r.Header.Values("Origin")) != 0 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		select {
		case capacity <- struct{}{}:
			defer func() { <-capacity }()
		default:
			http.Error(w, "too many requests", http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		switch r.URL.Path {
		case "/pair":
			if r.Method != http.MethodPost || r.URL.RawQuery != "" {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			redeem(w, s, Bearer(r.Header))
		case "/mcp":
			if r.Method != http.MethodPost || r.URL.RawQuery != "" {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			if _, err := s.Authenticate(Bearer(r.Header)); err != nil {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			mcpHandler.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	})
}

func redeem(w http.ResponseWriter, s state.Store, secret string) {
	var invite pending
	if len(secret) != 64 || state.Read(filepath.Join(s.Dir, "invite.json"), &invite) != nil ||
		!time.Now().Before(invite.Expires) || !state.Matches(invite.Digest, secret) {
		http.Error(w, "pairing rejected", http.StatusUnauthorized)
		return
	}
	used := filepath.Join(s.Dir, "used-invites")
	if os.MkdirAll(used, 0700) != nil || os.Mkdir(filepath.Join(used, state.Digest(secret)), 0700) != nil {
		http.Error(w, "pairing rejected", http.StatusUnauthorized)
		return
	}
	client, key, err := s.Register(invite.Device)
	if err != nil {
		http.Error(w, "pairing failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"device": invite.Device, "client": client.ID, "key": key})
}

func Host(ctx context.Context, s state.Store, bind string, server *mcp.Server, started io.Writer) error {
	ap, err := address(bind)
	if err != nil {
		return err
	}
	// Require the exact IP of a local interface, avoiding wildcard and DNS binds.
	interfaces, err := net.InterfaceAddrs()
	if err != nil {
		return err
	}
	local := false
	for _, addr := range interfaces {
		prefix, err := netip.ParsePrefix(addr.String())
		if err == nil && prefix.Addr() == ap.Addr() {
			local = true
		}
	}
	if !local {
		return errors.New("bind address must be assigned to a local private interface")
	}
	id, err := certificate(s, ap.Addr())
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("device identity is missing; run invite before host")
	}
	if err != nil {
		return err
	}
	inner := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	h := &http.Server{Addr: bind, Handler: handler(s, bind, inner), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 8 * time.Second,
		WriteTimeout: 125 * time.Second, MaxHeaderBytes: 16 << 10, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13,
			Certificates: []tls.Certificate{{Certificate: [][]byte{id.Cert}, PrivateKey: ed25519.PrivateKey(id.Key)}}}}
	l, err := net.Listen("tcp", bind)
	if err != nil {
		return err
	}
	defer l.Close()
	_, _ = io.WriteString(started, "Private MCP listening on https://"+bind+"/mcp\n")
	stop := context.AfterFunc(ctx, func() { _ = h.Close() })
	defer stop()
	err = h.ServeTLS(l, "", "")
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func Forget(s state.Store, id string) error {
	p, err := LoadPeer(s, id)
	if err != nil {
		return err
	}
	if err := removeKey(p.Client); err != nil {
		return err
	}
	return os.Remove(filepath.Join(s.Dir, "peers", p.Device+".json"))
}
