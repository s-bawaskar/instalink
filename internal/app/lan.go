package app

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
)

// lanRoutes: a phone that reached us through the VPS asks whether it is really on the same network. If so
// the page offers the direct LAN address, so big files skip the relay and run at Wi-Fi speed.
func (sv *Server) lanRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/lan", sv.auth(func(w http.ResponseWriter, r *http.Request) {
		// nginx sets X-Forwarded-For to the caller's address; a direct LAN request has none.
		phone := r.Header.Get("X-Forwarded-For")
		// Only requests that came through the relay carry the header. The address is always returned: the
		// phone's own IP can be masked (iCloud Private Relay), so "same" is a hint and the user can still try it.
		same, url := false, ""
		if sv.tun != nil && phone != "" {
			pc := sv.publicIP()
			same = phone == pc
			url = fmt.Sprintf("http://%s:%d", lanIP(), sv.port)
			log.Printf("lan: phone=%q pc=%q same=%v", phone, pc, same)
		}
		writeJSON(w, map[string]any{"same": same, "url": url})
	}))
}

// publicIP is this PC's address as the VPS sees it (cached for a couple of minutes).
func (sv *Server) publicIP() string {
	sv.ipMu.Lock()
	defer sv.ipMu.Unlock()
	if sv.ip != "" && time.Since(sv.ipAt) < 2*time.Minute {
		return sv.ip
	}
	// Dial the VPS by its address, not through DNS (a PC that resolved the name before it existed keeps
	// a cached "no such host"); the certificate is still checked against the public name.
	host, _, err := net.SplitHostPort(sv.tun.Host)
	if err != nil {
		host = sv.tun.Host
	}
	dial := func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(host, "443"))
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DialContext: dial}}
	resp, err := client.Get(strings.TrimRight(sv.tun.PublicURL, "/") + "/_ip")
	if err != nil {
		log.Printf("lan: public address lookup: %v", err)
		return sv.ip
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64))
	if resp.StatusCode == http.StatusOK {
		sv.ip, sv.ipAt = strings.TrimSpace(string(b)), time.Now()
	}
	return sv.ip
}
