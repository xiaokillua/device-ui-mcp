package link

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xiaokillua/device-ui-mcp/internal/state"
)

func TestExpiredIdentityCanBeReplaced(t *testing.T) {
	s := state.Store{Dir: t.TempDir()}
	ip := netip.MustParseAddr("192.168.1.2")
	path := certPath(s, ip)
	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	expired := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-2 * time.Hour), NotAfter: time.Now().Add(-time.Hour),
		IPAddresses: []net.IP{ip.AsSlice()},
	}
	cert, err := x509.CreateCertificate(rand.Reader, expired, expired, public, key)
	if err != nil {
		t.Fatal(err)
	}
	if err := state.Write(path, identity{Cert: cert, Key: key}); err != nil {
		t.Fatal(err)
	}
	if _, err := certificate(s, ip); !errors.Is(err, errIdentityExpired) {
		t.Fatalf("certificate expiry was not detected: %v", err)
	}
	_, fingerprint, err := CreateInvite(s, "192.168.1.2:7463", "test")
	if err != nil || fingerprint == state.Digest(string(cert)) {
		t.Fatalf("expired certificate was not replaced: %v", err)
	}
	id, err := certificate(s, ip)
	if err != nil || !state.Matches(fingerprint, string(id.Cert)) {
		t.Fatalf("replacement certificate is not usable: %v", err)
	}
}

func TestHostRejectsOriginWrongKeyAndPublicPeer(t *testing.T) {
	store := state.Store{Dir: t.TempDir()}
	h := handler(store, "192.168.1.2:7463", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	client, key, err := store.Register("fixture")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		peer, host, origin, key string
		status                  int
	}{
		{"192.168.1.3:1000", "192.168.1.2:7463", "https://evil.test", key, 403},
		{"192.168.1.3:1000", "untrusted.test", "", key, 403},
		{"203.0.113.2:1000", "192.168.1.2:7463", "", key, 403},
		{"192.168.1.3:1000", "192.168.1.2:7463", "", client.ID + "." + strings.Repeat("a", 64), 401},
		{"192.168.1.3:1000", "192.168.1.2:7463", "", key, 204},
	} {
		r := httptest.NewRequest(http.MethodPost, "https://"+tc.host+"/mcp", nil)
		r.RemoteAddr = tc.peer
		r.Header.Set("Authorization", "Bearer "+tc.key)
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		res := httptest.NewRecorder()
		h.ServeHTTP(res, r)
		if res.Code != tc.status {
			t.Errorf("got status %d, want %d", res.Code, tc.status)
		}
	}
}

func TestInviteRedeemsOnlyOnceConcurrently(t *testing.T) {
	s := state.Store{Dir: t.TempDir()}
	secret := strings.Repeat("b", 64)
	if err := state.Write(filepath.Join(s.Dir, "invite.json"), pending{"fixture", state.Digest(secret), time.Now().Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	results := make(chan int, 12)
	var wg sync.WaitGroup
	for range cap(results) {
		wg.Go(func() { r := httptest.NewRecorder(); redeem(r, s, secret); results <- r.Code })
	}
	wg.Wait()
	close(results)
	ok := 0
	for status := range results {
		if status == 200 {
			ok++
		} else if status != 401 {
			t.Fatalf("unexpected redemption status %d", status)
		}
	}
	if ok != 1 {
		t.Fatalf("%d clients got keys, want exactly one", ok)
	}
}
