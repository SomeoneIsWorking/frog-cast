package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"frog-cast/pkg/castapi"
)

const (
	prefBaseURL = "baseURL"
	prefName    = "instanceName"
	prefSecret  = "deviceSecret"
)

// showConnect lists the instances found on the LAN (searched on open) and
// offers the last one used and a manual address.
func (u *ui) showConnect() {
	u.closeSession()
	prefs := u.fyneApp.Preferences()

	// connect opens the instance's screens once it answers; until then the
	// instance list stays, saying it is connecting or why it can't.
	connecting := widget.NewLabel("")
	connecting.Importance = widget.LowImportance
	connecting.Alignment = fyne.TextAlignCenter
	connecting.Wrapping = fyne.TextWrapWord
	connecting.Hide()
	busy := false
	connect := func(name, base string) {
		if busy {
			return
		}
		busy = true
		connecting.SetText("Connecting to " + name + "…")
		connecting.Show()
		go func() {
			client, st, err := u.join(base, func() {
				connecting.SetText("Press Allow on " + name + " to let this phone in.")
			})
			fyne.Do(func() {
				busy = false
				if err != nil {
					connecting.SetText(connectFailure(name, base, err))
					return
				}
				connecting.Hide()
				prefs.SetString(prefBaseURL, base)
				prefs.SetString(prefName, name)
				u.openSession(name, client, st)
			})
		}()
	}

	// The last instance used; discovery corrects its address when the
	// instance moved or was first reached through another interface.
	last, lastName := prefs.String(prefBaseURL), prefs.String(prefName)
	if lastName == "" {
		lastName = strings.TrimPrefix(last, "http://")
	}

	var instances []castapi.CastInstance
	list := cardList(
		func() int { return len(instances) },
		func() fyne.CanvasObject { return newRow(theme.ComputerIcon()) },
		func(i widget.ListItemID, o fyne.CanvasObject) {
			o.(*row).set(instances[i].Name, fmt.Sprintf("%s:%d", instances[i].Host, instances[i].Port))
		},
	)
	list.OnSelected = func(i widget.ListItemID) {
		list.Unselect(i)
		connect(instances[i].Name, instances[i].URL)
	}

	searching := widget.NewActivity()
	status := widget.NewLabel("")
	status.Importance = widget.LowImportance
	status.Alignment = fyne.TextAlignCenter
	var rescan *widget.Button
	search := func() {
		rescan.Disable()
		searching.Start()
		searching.Show()
		status.SetText("Searching the network…")
		go func() {
			found, err := castapi.Discover(context.Background())
			fyne.Do(func() {
				searching.Stop()
				searching.Hide()
				rescan.Enable()
				instances = found
				list.Refresh()
				for _, in := range found {
					if in.Name == lastName && in.URL != last {
						last = in.URL
						prefs.SetString(prefBaseURL, last)
					}
				}
				switch {
				case err != nil:
					status.SetText("Search failed: " + err.Error())
				case len(found) == 0:
					status.SetText("No instances found. Is the remote API on?")
				default:
					status.SetText("")
				}
			})
		}()
	}
	rescan = widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), search)
	rescan.Importance = widget.LowImportance

	heading := section("ON THIS NETWORK")
	found := container.NewBorder(
		container.NewBorder(nil, nil, nil, container.NewHBox(searching, rescan), heading),
		status, nil, nil, list)

	address := widget.NewEntry()
	address.SetPlaceHolder("host:port, e.g. 192.168.1.20:9999")
	if last != "" {
		address.SetText(strings.TrimPrefix(last, "http://"))
	}
	manual := widget.NewButtonWithIcon("Connect", theme.LoginIcon(), func() {
		base := strings.TrimSpace(address.Text)
		if base == "" {
			u.fail(fmt.Errorf("enter the instance's address"))
			return
		}
		if !strings.Contains(base, "://") {
			base = "http://" + base
		}
		connect(strings.TrimPrefix(base, "http://"), base)
	})
	manualForm := container.NewVBox(address, manual)
	more := widget.NewAccordion(widget.NewAccordionItem("Connect by address", manualForm))

	logo, _ := badge(theme.MediaVideoIcon())
	hero := container.NewBorder(nil, nil, container.NewCenter(logo), nil, container.New(layout.NewCustomPaddedVBoxLayout(-16),
		heading1("Frog Cast"), note("Remote for the casts on your network")))
	top := []fyne.CanvasObject{container.New(layout.NewCustomPaddedLayout(12, 12, 0, 0), hero)}
	if last != "" {
		again := widget.NewButtonWithIcon("Reconnect to "+lastName, theme.MediaPlayIcon(), func() { connect(lastName, last) })
		again.Importance = widget.HighImportance
		top = append(top, again)
	}
	top = append(top, connecting)

	u.window.SetContent(container.New(layout.NewCustomPaddedLayout(12, 12, 14, 14), container.NewBorder(
		container.NewVBox(top...), card(more), nil, nil, found)))
	search()
}

// join connects to an instance, pairing with it first if it doesn't know this
// phone; asking runs when someone there has to allow it.
func (u *ui) join(base string, asking func()) (*castapi.Client, *castapi.PlaybackState, error) {
	name, err := castapi.New(base, "").Name()
	if err != nil {
		return nil, nil, err
	}
	client := castapi.New(base, castapi.DeviceKey(u.deviceSecret(), name))
	st, err := client.State()
	if errors.Is(err, castapi.ErrNotPaired) {
		fyne.Do(asking)
		if err := client.Pair(phoneName()); err != nil {
			return nil, nil, err
		}
		st, err = client.State()
	}
	return client, st, err
}

// deviceSecret is made on the first use and kept.
func (u *ui) deviceSecret() string {
	prefs := u.fyneApp.Preferences()
	secret := prefs.String(prefSecret)
	if secret == "" {
		secret = castapi.NewDeviceSecret()
		prefs.SetString(prefSecret, secret)
	}
	return secret
}

// phoneName is the phone's model, for whoever allows it.
func phoneName() string {
	out, err := exec.Command("getprop", "ro.product.model").Output()
	if name := strings.TrimSpace(string(out)); err == nil && name != "" {
		return name
	}
	return "Phone"
}

// connectFailure says why an instance didn't let the phone in: no answer
// (wrong network, instance off) or the instance's refusal.
func connectFailure(name, base string, err error) string {
	var unreachable *url.Error
	if errors.As(err, &unreachable) {
		return fmt.Sprintf("%s (%s) doesn't answer. Is the phone on the same Wi-Fi, and is the instance running?",
			name, strings.TrimPrefix(base, "http://"))
	}
	return fmt.Sprintf("%s refused the connection: %v", name, err)
}
