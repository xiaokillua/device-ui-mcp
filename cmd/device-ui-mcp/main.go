package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/xiaokillua/device-ui-mcp/internal/driver"
	"github.com/xiaokillua/device-ui-mcp/internal/link"
	"github.com/xiaokillua/device-ui-mcp/internal/protocol"
	"github.com/xiaokillua/device-ui-mcp/internal/state"
	"github.com/xiaokillua/device-ui-mcp/internal/ui"
	"golang.org/x/term"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		fmt.Println("device-ui-mcp <init | serve | doctor | invite | host | pair | forget | grant | lock | unlock | revoke | version>")
		return nil
	}
	if args[0] == "version" {
		fmt.Println(protocol.Version)
		return nil
	}
	root := os.Getenv("DEVICE_UI_MCP_HOME")
	if root == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		root = filepath.Join(dir, "device-ui-mcp")
	}
	if !filepath.IsAbs(root) {
		return errors.New("DEVICE_UI_MCP_HOME must be absolute")
	}
	s := state.Store{Dir: root}
	f := flag.NewFlagSet(args[0], flag.ContinueOnError)
	bind := f.String("bind", "", "private interface IP and port")
	device := f.String("device", "", "device ID")
	app := f.String("app", "", "approved app ID")
	client := f.String("client", "local", "paired client ID, or local (shared by all local agents using this OS account and profile)")
	control := f.Bool("control", false, "permit UI actions")
	screenshot := f.Bool("screenshot", false, "permit app-window capture")
	minutes := f.Int("minutes", 10, "lease duration in minutes, 1-30")
	fingerprint := f.String("fingerprint", "", "certificate fingerprint verified with the device owner")
	demo := f.Bool("demo", false, "configure the synthetic demo")
	peer := f.Bool("paired", false, "check a paired device rather than a local device")
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return errors.New("unexpected positional arguments; use --help")
	}
	switch args[0] {
	case "init":
		path := filepath.Join(root, "config.json")
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			return errors.New("configuration already exists or could not be checked")
		}
		config := state.Config{Devices: []state.DeviceConfig{}}
		if *demo {
			config.Devices = append(config.Devices, state.DeviceConfig{ID: "demo", Name: "Synthetic demo", Driver: "demo",
				Apps: []ui.App{{ID: "records", Name: "Test Records", Target: "records"}}})
		}
		if err := state.Write(path, config); err != nil {
			return err
		}
		fmt.Println(path)
		return nil
	case "pair":
		if err := trustedTerminal(); err != nil {
			return err
		}
		fmt.Fprint(os.Stderr, "Paste the one-time invite, then press Enter: ")
		input, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return err
		}
		p, err := link.Pair(ctx, s, strings.TrimSpace(string(input)), *fingerprint)
		if err != nil {
			return err
		}
		fmt.Printf("Paired %s. Client ID: %s\n", p.Device, p.Client)
		return nil
	case "forget":
		return link.Forget(s, *device)
	case "lock":
		return s.Lock(*device)
	case "unlock":
		if err := trustedTerminal(); err != nil {
			return err
		}
		return s.Unlock(*device)
	case "revoke":
		return s.Revoke(*client)
	}
	config, err := s.Config()
	if err != nil {
		return err
	}
	switch args[0] {
	case "grant":
		if err := trustedTerminal(); err != nil {
			return err
		}
		if *minutes < 1 || *minutes > 30 {
			return errors.New("choose a lease of 1 to 30 minutes")
		}
		if !configured(config, *device, *app) || *app == "" {
			return ui.Denied
		}
		if *client == "local" {
			fmt.Fprintln(os.Stderr, "Local grant scope: all agents using this OS account and profile, including Codex, Claude Code, Hermes and OpenClaw. Not restricted to the current agent.")
		}
		if err := s.Grant(*client, *device, *app, time.Duration(*minutes)*time.Minute, *control, *screenshot); err != nil {
			return err
		}
		fmt.Printf("Approved %s/%s for %s for %d minutes\n", *device, *app, *client, *minutes)
		return nil
	case "invite":
		if err := trustedTerminal(); err != nil {
			return err
		}
		if !configured(config, *device, "") {
			return ui.Denied
		}
		invite, hash, err := link.CreateInvite(s, *bind, *device)
		if err != nil {
			return err
		}
		fmt.Printf("Verify this fingerprint on the controller independently: %s\nOne-time invite (expires in five minutes): %s\n", hash, invite)
		return nil
	case "serve", "host", "doctor":
	default:
		return errors.New("unknown command; use --help")
	}
	if *peer && args[0] == "doctor" {
		p, err := link.LoadPeer(s, *device)
		if err != nil {
			return err
		}
		check, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		status, err := p.Status(check)
		if err != nil {
			return err
		}
		if !status.Online {
			return errors.New("paired MCP host is reachable, but the device is offline or its driver is unavailable")
		}
		fmt.Printf("Paired MCP handshake and tools/call succeeded for %s (%s): ready\n", status.ID, status.Platform)
		return nil
	}
	engine, cleanup, err := newEngine(config, s, args[0] == "host")
	if err != nil {
		return err
	}
	defer cleanup()
	switch args[0] {
	case "serve":
		return protocol.Local(engine, s).Run(ctx, &mcp.StdioTransport{})
	case "host":
		return link.Host(ctx, s, *bind, protocol.Remote(engine, s), os.Stderr)
	case "doctor":
		version := protocol.Version
		fmt.Printf("Device UI MCP %s on %s/%s\n", version, runtime.GOOS, runtime.GOARCH)
		local := protocol.Local(engine, s)
		clientTransport, serverTransport := mcp.NewInMemoryTransports()
		check, cancel := context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
		server, err := local.Connect(check, serverTransport, nil)
		if err != nil {
			return err
		}
		defer server.Close()
		mcpClient := mcp.NewClient(&mcp.Implementation{Name: "doctor", Version: version}, nil)
		session, err := mcpClient.Connect(check, clientTransport, nil)
		if err != nil {
			return err
		}
		defer session.Close()
		info, err := session.ListTools(check, nil)
		if err != nil {
			return err
		}
		fmt.Printf("MCP handshake and discovery OK (%d tools)\n", len(info.Tools))
		if len(engine.Targets) == 0 {
			fmt.Printf("No local devices. Configure %s\n", filepath.Join(s.Dir, "config.json"))
		}
		if *device != "" && engine.Targets[*device] == nil {
			return errors.New("unknown local device")
		}
		for id, t := range engine.Targets {
			if *device != "" && id != *device {
				continue
			}
			if err := t.Driver.Check(check); err != nil {
				fmt.Printf("%s: %s\n", id, err)
				if *device != "" {
					return errors.New("selected device is not ready")
				}
			} else {
				fmt.Printf("%s: ready\n", id)
			}
		}
	}
	return nil
}

func trustedTerminal() error {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return errors.New("run the authorization command in an interactive local terminal")
	}
	return nil
}

func configured(c state.Config, device, app string) bool {
	for _, target := range c.Devices {
		if target.ID != device {
			continue
		}
		if app == "" {
			return true
		}
		for _, candidate := range target.Apps {
			if candidate.ID == app {
				return true
			}
		}
	}
	return false
}

func newEngine(config state.Config, s state.Store, remote bool) (*ui.Engine, func(), error) {
	engine := &ui.Engine{Targets: map[string]*ui.Target{}, Policy: s.Policy}
	if remote {
		engine.Audit = func(principal, device, action, result string) {
			fmt.Fprintf(os.Stderr, "%s client=%s device=%s action=%s result=%s\n", time.Now().UTC().Format(time.RFC3339), principal, device, action, result)
		}
	}
	dir, err := os.MkdirTemp("", "device-ui-mcp-driver-*")
	if err != nil {
		return nil, nil, err
	}
	var mobile []*driver.Mobile
	cleanup := func() {
		for _, backend := range mobile {
			backend.Close()
		}
		_ = os.RemoveAll(dir)
	}
	for _, d := range config.Devices {
		var backend ui.Driver
		platform := d.Driver
		switch d.Driver {
		case "desktop":
			platform = runtime.GOOS
			if d.Executable != "" && !filepath.IsAbs(d.Executable) {
				cleanup()
				return nil, nil, errors.New("desktop executable must be an absolute path")
			}
			backend = driver.Desktop{Executable: d.Executable, Home: dir}
		case "android", "ios", "tvos":
			var m *driver.Mobile
			m, err = driver.NewMobile(d.Driver, d.Endpoint, d.UDID)
			if err != nil {
				cleanup()
				return nil, nil, err
			}
			mobile = append(mobile, m)
			backend = m
		case "demo":
			backend = &driver.Demo{}
		default:
			cleanup()
			return nil, nil, fmt.Errorf("%s: unknown driver", d.ID)
		}
		engine.Targets[d.ID] = &ui.Target{Device: ui.Device{ID: d.ID, Name: d.Name, Platform: platform}, Apps: d.Apps, Driver: backend}
	}
	return engine, cleanup, nil
}
