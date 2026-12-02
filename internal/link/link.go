package link

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/xiaokillua/device-ui-mcp/internal/state"
	"github.com/xiaokillua/device-ui-mcp/internal/ui"
	"github.com/xiaokillua/device-ui-mcp/internal/version"
	"github.com/zalando/go-keyring"
)

const service = "device-ui-mcp"

var sharedNetwork = netip.MustParsePrefix("100.64.0.0/10")

func private(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.Zone() == "" && (ip.IsPrivate() || sharedNetwork.Contains(ip))
}

func address(raw string) (netip.AddrPort, error) {
	ap, err := netip.ParseAddrPort(raw)
	if err != nil || !private(ap.Addr()) || ap.Port() == 0 {
		return ap, errors.New("use an explicit private IP and port")
	}
	return ap, nil
}

type identity struct {
	Cert []byte `json:"cert"`
	Key  []byte `json:"key"`
}

type Invite struct {
	Address string `json:"address"`
	Device  string `json:"device"`
	Cert    []byte `json:"certificate"`
	Code    string `json:"code"`
}

type pending struct {
	Device  string    `json:"device"`
	Digest  string    `json:"sha256"`
	Expires time.Time `json:"expires"`
}

type Peer struct {
	Address string `json:"address"`
	Device  string `json:"device"`
	Cert    []byte `json:"certificate"`
	Client  string `json:"client_id"`
}

var errIdentityExpired = errors.New("device certificate expired; create an invite, restart host, and pair again")

func (p Peer) token() (string, error) { return keyring.Get(service, p.Client) }

func removeKey(client string) error {
	err := keyring.Delete(service, client)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

func certPath(s state.Store, ip netip.Addr) string {
	return filepath.Join(s.Dir, "identity", state.Digest(ip.String())+".json")
}

func certificate(s state.Store, ip netip.Addr) (identity, error) {
	var id identity
	if err := state.Read(certPath(s, ip), &id); err != nil {
		return id, err
	}
	cert, err := x509.ParseCertificate(id.Cert)
	if err != nil || len(id.Key) != ed25519.PrivateKeySize {
		return id, errors.New("invalid local TLS identity")
	}
	key, ok := cert.PublicKey.(ed25519.PublicKey)
	if !ok || !bytes.Equal(key, ed25519.PrivateKey(id.Key).Public().(ed25519.PublicKey)) || cert.VerifyHostname(ip.String()) != nil {
		return id, errors.New("local certificate does not match its key or IP")
	}
	now := time.Now()
	if !now.Before(cert.NotAfter) {
		return id, errIdentityExpired
	}
	if now.Before(cert.NotBefore) {
		return id, errors.New("local certificate is not valid yet; check the system clock")
	}
	return id, nil
}

func CreateInvite(s state.Store, bind, device string) (string, string, error) {
	ap, err := address(bind)
	if err != nil || !state.ValidID(device) {
		return "", "", ui.Denied
	}
	id, err := certificate(s, ap.Addr())
	if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, errIdentityExpired) {
		return "", "", err
	}
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, errIdentityExpired) {
		pub, key, genErr := ed25519.GenerateKey(rand.Reader)
		if genErr != nil {
			return "", "", genErr
		}
		now := time.Now()
		serial, serialErr := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
		if serialErr != nil {
			return "", "", serialErr
		}
		template := &x509.Certificate{SerialNumber: serial, NotBefore: now.Add(-time.Minute), NotAfter: now.AddDate(1, 0, 0),
			IPAddresses: []net.IP{net.IP(ap.Addr().AsSlice())}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature}
		id.Cert, err = x509.CreateCertificate(rand.Reader, template, template, pub, key)
		if err != nil {
			return "", "", err
		}
		id.Key = key
		if err := state.Write(certPath(s, ap.Addr()), id); err != nil {
			return "", "", err
		}
	}
	code := ui.RandomID(32)
	if err := state.Write(filepath.Join(s.Dir, "invite.json"), pending{device, state.Digest(code), time.Now().Add(5 * time.Minute)}); err != nil {
		return "", "", err
	}
	b, err := json.Marshal(Invite{bind, device, id.Cert, code})
	return base64.RawURLEncoding.EncodeToString(b), state.Digest(string(id.Cert)), err
}

func pinnedClient(p Peer, token string) (*http.Client, error) {
	ap, err := address(p.Address)
	if err != nil {
		return nil, err
	}
	cert, err := x509.ParseCertificate(p.Cert)
	if err != nil {
		return nil, errors.New("invalid device certificate")
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	base := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: pool, ServerName: ap.Addr().String(),
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) != 1 || state.Digest(string(cs.PeerCertificates[0].Raw)) != state.Digest(string(p.Cert)) {
				return errors.New("device certificate changed")
			}
			return nil
		}}, DialContext: (&net.Dialer{Timeout: 3 * time.Second}).DialContext, DisableKeepAlives: true}
	return &http.Client{Timeout: 125 * time.Second, Transport: authTransport{base, token},
		CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("device redirects are disabled") }}, nil
}

type authTransport struct {
	base  http.RoundTripper
	token string
}

func (t authTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.token)
	return t.base.RoundTrip(r)
}

func Pair(ctx context.Context, s state.Store, bundle, fingerprint string) (Peer, error) {
	var inv Invite
	if len(bundle) > 5500 {
		return Peer{}, errors.New("invalid invite or certificate fingerprint")
	}
	decoded, err := base64.RawURLEncoding.DecodeString(bundle)
	if err != nil || len(decoded) > 4096 || json.Unmarshal(decoded, &inv) != nil || len(inv.Code) != 64 || !state.ValidID(inv.Device) ||
		!state.Matches(strings.ToLower(strings.TrimSpace(fingerprint)), string(inv.Cert)) {
		return Peer{}, errors.New("invalid invite or certificate fingerprint")
	}
	p := Peer{Address: inv.Address, Device: inv.Device, Cert: inv.Cert}
	if _, err := LoadPeer(s, p.Device); err == nil {
		return p, errors.New("device already paired; forget it before pairing again")
	} else if !errors.Is(err, os.ErrNotExist) {
		return p, err
	}
	client, err := pinnedClient(p, inv.Code)
	if err != nil {
		return p, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+p.Address+"/pair", nil)
	if err != nil {
		return p, err
	}
	res, err := client.Do(req)
	if err != nil {
		return p, errors.New("pairing connection failed; verify private network and certificate")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return p, errors.New("pairing rejected; ask for a fresh invite")
	}
	var grant struct{ Device, Client, Key string }
	if json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&grant) != nil || grant.Device != p.Device ||
		!state.ValidID(grant.Client) || !strings.HasPrefix(grant.Key, grant.Client+".") || len(grant.Key) != len(grant.Client)+65 {
		return p, errors.New("invalid pairing response")
	}
	p.Client = grant.Client
	if err := keyring.Set(service, p.Client, grant.Key); err != nil {
		return p, errors.New("could not save the pair key in the system credential store")
	}
	if err := state.Write(filepath.Join(s.Dir, "peers", p.Device+".json"), p); err != nil {
		_ = keyring.Delete(service, p.Client)
		return p, err
	}
	return p, nil
}

func LoadPeer(s state.Store, id string) (Peer, error) {
	var p Peer
	if !state.ValidID(id) {
		return p, ui.Denied
	}
	err := state.Read(filepath.Join(s.Dir, "peers", id+".json"), &p)
	if err == nil && (p.Device != id || !state.ValidID(p.Client)) {
		return p, ui.Denied
	}
	return p, err
}

func (p Peer) Call(ctx context.Context, name string, args any) (*mcp.CallToolResult, error) {
	token, err := p.token()
	if err != nil {
		return nil, errors.New("device key unavailable in system credential store")
	}
	httpClient, err := pinnedClient(p, token)
	if err != nil {
		return nil, err
	}
	return callRemote(ctx, "https://"+p.Address+"/mcp", httpClient, name, args)
}

func callRemote(ctx context.Context, endpoint string, httpClient *http.Client, name string, args any) (*mcp.CallToolResult, error) {
	c := mcp.NewClient(&mcp.Implementation{Name: service, Version: version.Current}, nil)
	session, err := c.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: endpoint,
		HTTPClient: httpClient, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if err != nil {
		return nil, errors.New("device connection failed; check network, certificate, and pairing")
	}
	defer session.Close()
	r, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		if !ui.ReadOnlyTool(name) {
			return nil, ui.Unknown
		}
		return nil, errors.New("device call failed")
	}
	return r, nil
}

func (p Peer) Status(ctx context.Context) (ui.Device, error) {
	r, err := p.Call(ctx, "list_devices", map[string]any{})
	if err != nil {
		return ui.Device{}, err
	}
	if r == nil || r.IsError {
		return ui.Device{}, errors.New("paired host responded but device discovery failed")
	}
	var info struct{ Result []ui.Device }
	b, err := json.Marshal(r.StructuredContent)
	if err != nil || json.Unmarshal(b, &info) != nil {
		return ui.Device{}, errors.New("paired host returned an invalid device status")
	}
	if len(info.Result) != 1 || info.Result[0].ID != p.Device {
		return ui.Device{}, errors.New("paired host responded but the device is paused or unavailable")
	}
	return info.Result[0], nil
}
