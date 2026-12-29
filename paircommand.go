package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"frog-cast/pkg/castapi"
)

const pairUsage = `Usage: frog-cast pair [--allow ID | --deny ID | --remove ID | --with ADDRESS]

Lists the devices that ask to control the instance running on this machine and
the ones already paired with it.

  --allow ID       let a waiting device in, for good
  --deny ID        turn a waiting device away
  --remove ID      unpair a device
  --with ADDRESS   pair this machine with another instance (host:port), and wait
                   until it is allowed there
`

// runPair answers for the instance on this machine, or pairs this machine
// with another one.
func runPair(args []string, out io.Writer) error {
	set := flag.NewFlagSet("pair", flag.ContinueOnError)
	set.SetOutput(out)
	allow, deny := set.String("allow", "", ""), set.String("deny", "", "")
	remove, with := set.String("remove", "", ""), set.String("with", "", "")
	set.Usage = func() { fmt.Fprint(out, pairUsage) }
	if err := set.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if set.NArg() > 0 || set.NFlag() > 1 {
		return fmt.Errorf("one option at a time\n%s", pairUsage)
	}
	p, err := newPairing(nil)
	if err != nil {
		return err
	}
	if *with != "" {
		client, err := p.clientOf(*with)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, "Waiting to be allowed on", *with)
		if err := client.Pair(hostnameOrDefault()); err != nil {
			return err
		}
		fmt.Fprintln(out, "Paired")
		return nil
	}

	base := fmt.Sprintf("http://127.0.0.1:%d/pair/devices", NewSettingsStore().Get().RemoteAPIPort)
	method, body := http.MethodGet, []byte(nil)
	switch {
	case *allow != "" || *deny != "":
		method = http.MethodPost
		body, err = json.Marshal(pairAnswer{ID: *allow + *deny, Allow: *allow != ""})
	case *remove != "":
		method = http.MethodDelete
		base += "?" + url.Values{"id": {*remove}}.Encode()
	}
	if err != nil {
		return err
	}
	req, err := http.NewRequest(method, base, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("X-Cast-Token", p.ownKey())
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return fmt.Errorf("no instance answers on this machine: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var refusal errorResponse
		_ = json.NewDecoder(resp.Body).Decode(&refusal)
		return fmt.Errorf("the instance refused: %s %s", resp.Status, refusal.Error)
	}
	var devices pairDevices
	if err := json.NewDecoder(resp.Body).Decode(&devices); err != nil {
		return err
	}
	for _, d := range devices.Asking {
		fmt.Fprintf(out, "asking  %s  %s (%s)\n", d.ID, d.Name, d.Addr)
	}
	for _, d := range devices.Paired {
		fmt.Fprintf(out, "paired  %s  %s, since %s\n", d.ID, d.Name, d.Added)
	}
	if len(devices.Asking)+len(devices.Paired) == 0 {
		fmt.Fprintln(out, "No devices")
	}
	return nil
}

// clientOf is a client of another instance with this machine's key for it.
func (p *pairing) clientOf(address string) (*castapi.Client, error) {
	name, err := castapi.New(address, "").Name()
	if err != nil {
		return nil, err
	}
	return castapi.New(address, castapi.DeviceKey(p.secret, name)), nil
}
