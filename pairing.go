package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"frog-cast/pkg/castapi"
	"frog-cast/pkg/events"
	"frog-cast/pkg/folders"
)

const (
	// pairStale is after how long without asking again a device gave up.
	pairStale = 15 * time.Second
	// deniedFor keeps a denied device from asking again at once.
	deniedFor = time.Minute
	// maxPairAsking bounds how many devices ask at a time.
	maxPairAsking = 3
	maxDeviceName = 40
)

var (
	deviceKeyFormat = regexp.MustCompile(`^[0-9a-f]{64}$`)
	errPairNotFound = errors.New("no such device")
	errPairBusy     = errors.New("too many devices are asking to pair")
)

// PairedDevice may control this instance. Only its key's hash is kept.
type PairedDevice struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Hash  string `json:"hash,omitempty"`
	Added string `json:"added"` // RFC 3339
}

// PairAsk is a device waiting to be allowed.
type PairAsk struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Addr string `json:"addr"`
}

type pairAsking struct {
	PairAsk
	hash   string
	seen   time.Time
	denied bool
	done   chan struct{} // closed once answered or given up
}

// pairing owns which devices may control this instance.
type pairing struct {
	path   string
	secret string // this machine's own, see castapi.NewDeviceSecret
	// ask shows a waiting device to someone; done closes when it is settled.
	ask func(ask PairAsk, done <-chan struct{})

	mu     sync.Mutex
	paired []PairedDevice
	asking map[string]*pairAsking // by ID
}

// newPairing reads the paired devices and this machine's secret, making the
// secret on the first run.
func newPairing(ask func(PairAsk, <-chan struct{})) (*pairing, error) {
	dir := folders.GetConfig()
	p := &pairing{path: filepath.Join(dir, "paired.json"), ask: ask, asking: map[string]*pairAsking{}}
	data, err := os.ReadFile(p.path)
	if err == nil {
		err = json.Unmarshal(data, &p.paired)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("reading the paired devices: %w", err)
	}
	p.secret, err = deviceSecret(filepath.Join(dir, "device.key"))
	return p, err
}

func deviceSecret(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		return strings.TrimSpace(string(data)), nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("reading this device's key: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	secret := castapi.NewDeviceSecret()
	// Another process of this machine may be making it too; the first one wins.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return deviceSecret(path)
	}
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(secret); err != nil {
		f.Close()
		return "", err
	}
	return secret, f.Close()
}

func hashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// ownKey lets this machine's own terminal in to answer for the instance.
func (p *pairing) ownKey() string { return castapi.DeviceKey(p.secret, "\x00own") }

func (p *pairing) isOwn(key string) bool { return hashKey(key) == hashKey(p.ownKey()) }

func (p *pairing) allows(key string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.has(hashKey(key))
}

func (p *pairing) has(hash string) bool {
	return slices.ContainsFunc(p.paired, func(d PairedDevice) bool { return d.Hash == hash })
}

// request answers a device that asks to pair, showing it to someone the first
// time.
func (p *pairing) request(name, key, addr string) (string, error) {
	hash := hashKey(key)
	id := hash[:8]
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.has(hash) {
		return castapi.PairAllowed, nil
	}
	p.forgetStale()
	if a := p.asking[id]; a != nil {
		if a.denied {
			return castapi.PairDenied, nil
		}
		a.seen = time.Now()
		return castapi.PairWaiting, nil
	}
	if len(p.asking) >= maxPairAsking {
		return "", errPairBusy
	}
	a := &pairAsking{PairAsk: PairAsk{ID: id, Name: name, Addr: addr}, hash: hash, seen: time.Now(), done: make(chan struct{})}
	p.asking[id] = a
	logger.Info("A device asks to pair", "name", name, "addr", addr, "id", id)
	time.AfterFunc(pairStale, func() { p.watch(a) })
	go p.ask(a.PairAsk, a.done)
	return castapi.PairWaiting, nil
}

// watch takes a device off once it stopped asking.
func (p *pairing) watch(a *pairAsking) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.forgetStale()
	if p.asking[a.ID] == a {
		time.AfterFunc(pairStale, func() { p.watch(a) })
	}
}

func (p *pairing) forgetStale() {
	for id, a := range p.asking {
		limit := pairStale
		if a.denied {
			limit = deniedFor
		}
		if time.Since(a.seen) >= limit {
			if !a.denied {
				close(a.done)
			}
			delete(p.asking, id)
		}
	}
}

// answer allows or denies a waiting device.
func (p *pairing) answer(id string, allow bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	a := p.asking[id]
	if a == nil || a.denied {
		return errPairNotFound
	}
	if allow {
		paired := append(slices.Clone(p.paired), PairedDevice{ID: id, Name: a.Name, Hash: a.hash, Added: time.Now().Format(time.RFC3339)})
		if err := p.save(paired); err != nil {
			return err
		}
		delete(p.asking, id)
	}
	a.denied, a.seen = !allow, time.Now()
	close(a.done)
	logger.Info("Pairing answered", "name", a.Name, "id", id, "allowed", allow)
	return nil
}

func (p *pairing) remove(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	left := slices.DeleteFunc(slices.Clone(p.paired), func(d PairedDevice) bool { return d.ID == id })
	if len(left) == len(p.paired) {
		return errPairNotFound
	}
	return p.save(left)
}

// save writes the paired devices and takes them over once they are on disk.
func (p *pairing) save(paired []PairedDevice) error {
	data, err := json.MarshalIndent(paired, "", "  ")
	if err != nil {
		return err
	}
	tmp := p.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, p.path); err != nil {
		return err
	}
	p.paired = paired
	return nil
}

// pairDevices is GET /pair/devices.
type pairDevices struct {
	Asking []PairAsk      `json:"asking"`
	Paired []PairedDevice `json:"paired"`
}

func (p *pairing) devices() pairDevices {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.forgetStale()
	out := pairDevices{Asking: []PairAsk{}, Paired: []PairedDevice{}}
	for _, a := range p.asking {
		if !a.denied {
			out.Asking = append(out.Asking, a.PairAsk)
		}
	}
	for _, d := range p.paired {
		d.Hash = ""
		out.Paired = append(out.Paired, d)
	}
	return out
}

// askToPair shows a waiting device in the app's window, or as a desktop
// notification when there is none.
func (a *App) askToPair(ask PairAsk, done <-chan struct{}) {
	if a.hasWindow {
		events.Emit("pair:ask", ask)
		<-done
		events.Emit("pair:settled", ask.ID)
		return
	}
	allow, answered, err := notifyPairing(ask, done)
	if err != nil {
		logger.Warn("No desktop to ask on; use `frog-cast pair`", "device", ask.Name, "error", err)
		return
	}
	if answered {
		if err := a.pairing.answer(ask.ID, allow); err != nil {
			logger.Error("Pairing failed", "device", ask.Name, "error", err)
		}
	}
}

// AnswerPairing allows or denies a device that asks to control this instance.
func (a *App) AnswerPairing(id string, allow bool) error {
	return a.pairing.answer(id, allow)
}

// deviceName keeps a name sent by a device to one short printable line.
func deviceName(name string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, name))
	if r := []rune(name); len(r) > maxDeviceName {
		name = string(r[:maxDeviceName])
	}
	return name
}

// handlePair is a device asking to pair. POST /pair (castapi.PairRequest)
func (h *HTTPServer) handlePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return
	}
	var req castapi.PairRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}
	name := deviceName(req.Name)
	if name == "" || !deviceKeyFormat.MatchString(req.Key) {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "a name and a key are required"})
		return
	}
	addr, _, _ := net.SplitHostPort(r.RemoteAddr)
	status, err := h.app.pairing.request(name, req.Key, addr)
	if err != nil {
		writeJSON(w, http.StatusTooManyRequests, errorResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, castapi.PairResponse{Status: status})
}

// pairAnswer is the body for POST /pair/devices.
type pairAnswer struct {
	ID    string `json:"id"`
	Allow bool   `json:"allow"`
}

// handlePairDevices lists the devices, answers one or removes one, for this
// machine's own terminal only. GET, POST (pairAnswer), DELETE ?id=
func (h *HTTPServer) handlePairDevices(w http.ResponseWriter, r *http.Request) {
	if !h.app.pairing.isOwn(r.Header.Get("X-Cast-Token")) {
		writeJSON(w, http.StatusForbidden, errorResponse{Error: "only on the instance's own machine"})
		return
	}
	var err error
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		var req pairAnswer
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
			return
		}
		err = h.app.pairing.answer(req.ID, req.Allow)
	case http.MethodDelete:
		err = h.app.pairing.remove(r.URL.Query().Get("id"))
	default:
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
		return
	}
	switch {
	case errors.Is(err, errPairNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: err.Error()})
	case err != nil:
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: err.Error()})
	default:
		writeJSON(w, http.StatusOK, h.app.pairing.devices())
	}
}
