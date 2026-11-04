package app

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// tunnelConf (tunnel.json in the data dir) makes the PC dial out to a VPS and publish itself there, so the
// phone can use one permanent https address from anywhere. Without the file nothing in here runs.
type tunnelConf struct {
	Host       string `json:"host"`       // VPS as host or host:port (port defaults to 22)
	User       string `json:"user"`       // SSH user on the VPS
	KeyFile    string `json:"keyFile"`    // private key; relative paths are inside the data dir
	HostKey    string `json:"hostKey"`    // the VPS's host key in authorized_keys format, pinned
	RemotePort int    `json:"remotePort"` // loopback port on the VPS that its web server proxies to
	PublicURL  string `json:"publicUrl"`  // address the phone uses, e.g. https://link.example.com
	dir        string
}

func loadTunnel(dir string) (tunnelConf, bool) {
	var c tunnelConf
	b, err := os.ReadFile(filepath.Join(dir, "tunnel.json"))
	if err != nil {
		return c, false
	}
	if err := json.Unmarshal(b, &c); err != nil || c.Host == "" || c.User == "" || c.RemotePort == 0 {
		log.Printf("tunnel: ignoring tunnel.json: %v", err)
		return c, false
	}
	c.dir = dir
	return c, true
}

// baseURL is what a phone should open: the public address when a tunnel is set up, else the LAN one.
func (sv *Server) baseURL() string {
	if sv.tun != nil && sv.tun.PublicURL != "" {
		return strings.TrimRight(sv.tun.PublicURL, "/")
	}
	return fmt.Sprintf("http://%s:%d", lanIP(), sv.port)
}

// serveTunnel listens on 127.0.0.1:port+1 and treats everything there as remote (see markRemote), then
// keeps the tunnel to the VPS alive, forwarding into that listener.
func (sv *Server) serveTunnel(h http.Handler) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", sv.port+1))
	if err != nil {
		log.Printf("tunnel: %v", err)
		return
	}
	go func() { log.Printf("tunnel: listener stopped: %v", http.Serve(ln, markRemote(h))) }()
	go sv.tun.run(ln.Addr().String())
}

// run reconnects forever; the VPS drops the forward when we vanish, so a fresh dial just works.
func (c *tunnelConf) run(local string) {
	wait := 5 * time.Second
	for {
		start := time.Now()
		err := c.once(local)
		log.Printf("tunnel: disconnected: %v", err)
		if time.Since(start) > time.Minute {
			wait = 5 * time.Second
		}
		time.Sleep(wait)
		wait = min(wait*2, time.Minute)
	}
}

func (c *tunnelConf) once(local string) error {
	keyFile := c.KeyFile
	if !filepath.IsAbs(keyFile) {
		keyFile = filepath.Join(c.dir, keyFile)
	}
	keyBytes, err := os.ReadFile(keyFile)
	if err != nil {
		return err
	}
	signer, err := ssh.ParsePrivateKey(keyBytes)
	if err != nil {
		return err
	}
	hostKey, _, _, _, err := ssh.ParseAuthorizedKey([]byte(c.HostKey))
	if err != nil {
		return fmt.Errorf("hostKey: %w", err)
	}
	addr := c.Host
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(addr, "22")
	}
	cfg := &ssh.ClientConfig{
		User:            c.User,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: ssh.FixedHostKey(hostKey),
		// Only offer the pinned key's type, or the server may present another key and fail the pin.
		HostKeyAlgorithms: []string{hostKey.Type()},
		Timeout:           15 * time.Second,
	}
	conn, err := (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 20 * time.Second}).Dial("tcp", addr)
	if err != nil {
		return err
	}
	conn.SetDeadline(time.Now().Add(20 * time.Second)) // the handshake has no timeout of its own
	cc, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		conn.Close()
		return err
	}
	client := ssh.NewClient(cc, chans, reqs)
	defer client.Close()
	ln, err := client.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", c.RemotePort))
	if err != nil {
		return err
	}
	conn.SetDeadline(time.Time{})
	log.Printf("tunnel: up, %s -> this PC", c.PublicURL)

	// A laptop that slept leaves a dead connection that TCP alone notices late; probe it.
	go func() {
		tick := time.NewTicker(20 * time.Second)
		defer tick.Stop()
		for range tick.C {
			done := make(chan error, 1)
			go func() { _, _, err := client.SendRequest("keepalive@openssh.com", true, nil); done <- err }()
			select {
			case err := <-done:
				if err != nil {
					return
				}
			case <-time.After(15 * time.Second):
				client.Close()
				return
			}
		}
	}()

	for {
		in, err := ln.Accept()
		if err != nil {
			return err
		}
		go func() {
			out, err := net.Dial("tcp", local)
			if err != nil {
				in.Close()
				return
			}
			go func() { io.Copy(out, in); out.Close() }()
			io.Copy(in, out)
			in.Close()
		}()
	}
}
