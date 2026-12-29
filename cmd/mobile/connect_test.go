package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"frog-cast/pkg/castapi"
)

// Reconnect opens the instance's screens only once it answers.
func TestReconnectNeedsTheInstanceToAnswer(t *testing.T) {
	a := test.NewTempApp(t)
	w := test.NewWindow(nil)
	w.Resize(fyne.NewSize(390, 844))
	u := &ui{fyneApp: a, window: w}

	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	a.Preferences().SetString(prefBaseURL, down.URL)
	a.Preferences().SetString(prefName, "fedora")
	u.showConnect()
	test.Tap(findButton(t, w.Content(), "Reconnect to fedora"))
	waitFor(t, func() bool { return findLabel(w.Content(), "doesn't answer") != nil })
	if u.session != nil {
		t.Fatal("the session opened although the instance doesn't answer")
	}

	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ping" {
			json.NewEncoder(w).Encode(castapi.PingResponse{OK: true, Name: "fedora"})
			return
		}
		if r.URL.Path != "/state" {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(castapi.PlaybackState{Status: "STOPPED"})
	}))
	t.Cleanup(up.Close)
	a.Preferences().SetString(prefBaseURL, up.URL)
	u.showConnect()
	test.Tap(findButton(t, w.Content(), "Reconnect to fedora"))
	waitFor(t, func() bool { return u.session != nil })
	u.closeSession()
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("timed out")
}

func walk(o fyne.CanvasObject, visit func(fyne.CanvasObject) bool) fyne.CanvasObject {
	if visit(o) {
		return o
	}
	var children []fyne.CanvasObject
	switch v := o.(type) {
	case *fyne.Container:
		children = v.Objects
	case fyne.Widget:
		children = test.WidgetRenderer(v).Objects()
	}
	for _, c := range children {
		if found := walk(c, visit); found != nil {
			return found
		}
	}
	return nil
}

func findButton(t *testing.T, root fyne.CanvasObject, text string) *widget.Button {
	t.Helper()
	b := walk(root, func(o fyne.CanvasObject) bool {
		b, ok := o.(*widget.Button)
		return ok && b.Text == text
	})
	if b == nil {
		t.Fatalf("no %q button", text)
	}
	return b.(*widget.Button)
}

func findLabel(root fyne.CanvasObject, part string) *widget.Label {
	l := walk(root, func(o fyne.CanvasObject) bool {
		l, ok := o.(*widget.Label)
		return ok && l.Visible() && strings.Contains(l.Text, part)
	})
	if l == nil {
		return nil
	}
	return l.(*widget.Label)
}
