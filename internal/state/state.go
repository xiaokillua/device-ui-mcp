package state

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/xiaokillua/device-ui-mcp/internal/ui"
)

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

func ValidID(id string) bool { return idPattern.MatchString(id) }

type DeviceConfig struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Driver     string   `json:"driver"`
	Executable string   `json:"executable,omitempty"`
	Endpoint   string   `json:"endpoint,omitempty"`
	UDID       string   `json:"udid,omitempty"`
	Apps       []ui.App `json:"apps"`
}

type Config struct {
	Devices []DeviceConfig `json:"devices"`
}

type Store struct{ Dir string }

func Read(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	dec := json.NewDecoder(io.LimitReader(f, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return errors.New("unexpected trailing JSON")
	}
	return nil
}

func Write(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(v)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func (s Store) Config() (Config, error) {
	var config Config
	if err := Read(filepath.Join(s.Dir, "config.json"), &config); err != nil && !errors.Is(err, os.ErrNotExist) {
		return config, err
	}
	seen := map[string]bool{}
	if len(config.Devices) > 32 {
		return config, errors.New("at most 32 configured devices are supported")
	}
	for _, d := range config.Devices {
		if !ValidID(d.ID) || seen[d.ID] || strings.TrimSpace(d.Name) == "" {
			return config, errors.New("invalid or duplicate device ID or name")
		}
		seen[d.ID] = true
		apps := map[string]bool{}
		for _, app := range d.Apps {
			if !ValidID(app.ID) || apps[app.ID] || strings.TrimSpace(app.Name) == "" || strings.TrimSpace(app.Target) == "" || strings.HasPrefix(app.Target, "-") {
				return config, fmt.Errorf("invalid or duplicate app on %s", d.ID)
			}
			apps[app.ID] = true
		}
	}
	return config, nil
}

type Client struct {
	ID      string    `json:"id"`
	Device  string    `json:"device"`
	Digest  string    `json:"sha256"`
	Expires time.Time `json:"expires"`
}

func clientPath(s Store, id string) string { return filepath.Join(s.Dir, "clients", id+".json") }

func (s Store) Client(id string) (Client, error) {
	var c Client
	if !ValidID(id) || id == "local" || Read(clientPath(s, id), &c) != nil || c.ID != id || !time.Now().Before(c.Expires) {
		return c, ui.Denied
	}
	return c, nil
}

func (s Store) Register(device string) (Client, string, error) {
	secret := ui.RandomID(32)
	c := Client{ui.RandomID(16), device, Digest(secret), time.Now().Add(30 * 24 * time.Hour)}
	return c, c.ID + "." + secret, Write(clientPath(s, c.ID), c)
}

func (s Store) Authenticate(token string) (Client, error) {
	id, secret, _ := strings.Cut(token, ".")
	c, err := s.Client(id)
	if len(secret) != 64 || err != nil || !Matches(c.Digest, secret) {
		return Client{}, ui.Denied
	}
	return c, nil
}

func Digest(value string) string {
	h := sha256.Sum256([]byte(value))
	return hex.EncodeToString(h[:])
}

func Matches(digest, value string) bool {
	return subtle.ConstantTimeCompare([]byte(digest), []byte(Digest(value))) == 1
}

type Lease struct {
	Expires    time.Time `json:"expires"`
	Control    bool      `json:"control"`
	Screenshot bool      `json:"screenshot"`
	Epoch      string    `json:"epoch,omitempty"`
}

type deviceGate struct {
	Epoch  string `json:"epoch"`
	Paused bool   `json:"paused"`
}

func (s Store) leasePath(client, device, app string) string {
	return filepath.Join(s.Dir, "leases", device, app, client+".json")
}

func (s Store) Grant(client, device, app string, ttl time.Duration, control, screenshot bool) error {
	if !ValidID(client) || !ValidID(device) || !ValidID(app) || ttl <= 0 || ttl > 30*time.Minute || (!control && !screenshot) {
		return ui.Denied
	}
	gate, err := s.gate(device)
	if err != nil || gate.Paused {
		return ui.Denied
	}
	if client != "local" {
		c, err := s.Client(client)
		if err != nil || c.Device != device {
			return ui.Denied
		}
	}
	// A grant written concurrently with lock/unlock cannot become valid in a new epoch.
	lease := Lease{Expires: time.Now().Add(ttl), Control: control, Screenshot: screenshot, Epoch: gate.Epoch}
	return Write(s.leasePath(client, device, app), lease)
}

func (s Store) Lock(device string) error { return s.setGate(device, true) }

func (s Store) lockPath(device string) string { return filepath.Join(s.Dir, "locks", device+".json") }

func (s Store) gate(device string) (deviceGate, error) {
	var gate deviceGate
	err := Read(s.lockPath(device), &gate)
	if errors.Is(err, os.ErrNotExist) {
		return deviceGate{}, nil
	}
	if err != nil {
		return deviceGate{}, err
	}
	if gate.Epoch == "" {
		// Earlier versions stored an empty object to mark a paused device.
		gate.Paused = true
	}
	return gate, nil
}

func (s Store) Unlock(device string) error { return s.setGate(device, false) }

func (s Store) setGate(device string, paused bool) error {
	if !ValidID(device) {
		return ui.Denied
	}
	return Write(s.lockPath(device), deviceGate{Epoch: ui.RandomID(16), Paused: paused})
}

func (s Store) Revoke(client string) error {
	if !ValidID(client) || client == "local" {
		return ui.Denied
	}
	return os.Remove(clientPath(s, client))
}

func (s Store) Policy(p ui.Principal, device, app, action string) error {
	if !ValidID(p.ID) || !ValidID(device) {
		return ui.Denied
	}
	if p.ID != "local" {
		client, err := s.Client(p.ID)
		if err != nil || client.Device != device {
			return ui.Denied
		}
	}
	gate, err := s.gate(device)
	if err != nil || gate.Paused {
		return ui.Denied
	}
	switch action {
	case "list_devices", "list_apps", "snapshot", "find_element", "wait_for":
		return nil
	case "open_app", "click", "click_element", "set_text", "set_element_text", "scroll", "screenshot":
		if !ValidID(app) {
			return ui.Denied
		}
		var lease Lease
		if Read(s.leasePath(p.ID, device, app), &lease) != nil || lease.Epoch != gate.Epoch || !time.Now().Before(lease.Expires) {
			return ui.Denied
		}
		current, err := s.gate(device)
		if err != nil || current != gate {
			return ui.Denied
		}
		if (action == "screenshot" && lease.Screenshot) || (action != "screenshot" && lease.Control) {
			return nil
		}
	}
	return ui.Denied
}
