package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"frog-cast/pkg/castapi"
	"frog-cast/pkg/folders"
)

// A device gets nowhere until it is allowed, stays paired over a restart, and
// is out again once removed; nobody but this machine answers for it.
func TestADeviceControlsNothingUntilAllowed(t *testing.T) {
	a, _ := newTestApp(t)
	a.playbackState.Status = "STOPPED"
	var allow bool
	start := func() {
		var err error
		a.pairing, err = newPairing(func(ask PairAsk, _ <-chan struct{}) {
			if err := a.pairing.answer(ask.ID, allow); err != nil {
				t.Error(err)
			}
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	start()
	h := NewHTTPServer(a)
	mux := http.NewServeMux()
	mux.HandleFunc("/ping", h.handlePing)
	mux.HandleFunc("/state", h.handleState)
	mux.HandleFunc("/pair", h.handlePair)
	mux.HandleFunc("/pair/devices", h.handlePairDevices)
	srv := httptest.NewServer(h.withMiddleware(mux))
	defer srv.Close()

	name, err := castapi.New(srv.URL, "").Name()
	if err != nil {
		t.Fatal(err)
	}
	device := func() *castapi.Client {
		return castapi.New(srv.URL, castapi.DeviceKey(castapi.NewDeviceSecret(), name))
	}
	stranger, phone := device(), device()
	if err := stranger.Pair("Stranger"); err == nil {
		t.Error("a denied device paired")
	}
	allow = true
	if err := phone.Pair("Phone"); err != nil {
		t.Fatal(err)
	}
	start() // the instance starts again
	if _, err := phone.State(); err != nil {
		t.Errorf("the paired phone after a restart: %v", err)
	}
	if _, err := stranger.State(); !errors.Is(err, castapi.ErrNotPaired) {
		t.Errorf("the denied device: %v", err)
	}

	request := func(key, origin string) int {
		r, _ := http.NewRequest(http.MethodGet, srv.URL+"/pair/devices", nil)
		r.Header.Set("X-Cast-Token", key)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := request(phone.Token, ""); code != http.StatusForbidden {
		t.Errorf("a paired device may answer for others: %d", code)
	}
	if code := request(a.pairing.ownKey(), "https://example.test"); code != http.StatusForbidden {
		t.Errorf("a web page got through: %d", code)
	}
	if code := request(a.pairing.ownKey(), ""); code != http.StatusOK {
		t.Errorf("this machine's own terminal: %d", code)
	}

	for _, d := range a.pairing.devices().Paired {
		if err := a.pairing.remove(d.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := phone.State(); !errors.Is(err, castapi.ErrNotPaired) {
		t.Errorf("a removed device: %v", err)
	}
	if !strings.HasPrefix(a.pairing.path, folders.GetConfig()) {
		t.Fatal("paired devices kept outside the config folder")
	}
}
