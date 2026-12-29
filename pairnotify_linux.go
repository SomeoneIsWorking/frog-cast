package main

import (
	"fmt"
	"html"

	"github.com/godbus/dbus/v5"
)

const (
	notifyName  = "org.freedesktop.Notifications"
	notifyPath  = "/org/freedesktop/Notifications"
	notifyEvent = notifyName + ".ActionInvoked"
)

// notifyPairing asks with a desktop notification until someone answers it or
// done closes; answered is false when nobody did.
func notifyPairing(ask PairAsk, done <-chan struct{}) (allow, answered bool, err error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false, false, err
	}
	defer conn.Close()
	if err := conn.AddMatchSignal(dbus.WithMatchInterface(notifyName), dbus.WithMatchMember("ActionInvoked")); err != nil {
		return false, false, err
	}
	signals := make(chan *dbus.Signal, 16)
	conn.Signal(signals)
	service := conn.Object(notifyName, notifyPath)
	hints := map[string]dbus.Variant{"suppress-sound": dbus.MakeVariant(true)}
	var id uint32
	if err := service.Call(notifyName+".Notify", 0, "Frog Cast", uint32(0), "video-display",
		"Allow "+ask.Name+"?", html.EscapeString(fmt.Sprintf("%s (%s) asks to cast and control Frog Cast on this computer.", ask.Name, ask.Addr)),
		[]string{"allow", "Allow", "deny", "Deny"}, hints, int32(0)).Store(&id); err != nil {
		return false, false, err
	}
	defer service.Call(notifyName+".CloseNotification", 0, id)
	for {
		select {
		case <-done:
			return false, false, nil
		case s, ok := <-signals:
			if !ok {
				return false, false, dbus.ErrClosed
			}
			var from uint32
			var action string
			if s.Name != notifyEvent || dbus.Store(s.Body, &from, &action) != nil || from != id {
				continue
			}
			if action == "allow" || action == "deny" {
				return action == "allow", true, nil
			}
		}
	}
}
