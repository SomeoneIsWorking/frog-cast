package castapi

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"time"
)

// A device pairs with an instance once: it asks with a key of its own, someone
// at the instance allows it, and the key goes with every later request.

var (
	// ErrNotPaired: the instance doesn't know this device; Pair with it.
	ErrNotPaired  = errors.New("not paired with this instance")
	errPairDenied = errors.New("the pairing was denied")
	errPairNoOne  = errors.New("nobody allowed the pairing")
)

// How long a device waits to be allowed, and how often it asks.
const (
	pairWait  = 2 * time.Minute
	pairEvery = time.Second
)

// PairRequest is a device asking to pair (POST /pair).
type PairRequest struct {
	Name string `json:"name"` // the device's, shown to whoever allows it
	Key  string `json:"key"`
}

// PairResponse answers it; the device asks again while it is PairWaiting.
type PairResponse struct {
	Status string `json:"status"`
}

const (
	PairWaiting = "waiting"
	PairAllowed = "allowed"
	PairDenied  = "denied"
)

// NewDeviceSecret is what a device derives its keys from. It is made once and
// never sent.
func NewDeviceSecret() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// DeviceKey is the device's key for one instance. Each gets another, so none
// can use it on the next.
func DeviceKey(secret, instance string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(instance))
	return hex.EncodeToString(mac.Sum(nil))
}

// Pair asks the instance to let this device in and waits until someone there
// allows or denies it.
func (c *Client) Pair(device string) error {
	for deadline := time.Now().Add(pairWait); time.Now().Before(deadline); time.Sleep(pairEvery) {
		var resp PairResponse
		if err := c.do(http.MethodPost, "/pair", PairRequest{Name: device, Key: c.Token}, &resp); err != nil {
			return err
		}
		switch resp.Status {
		case PairAllowed:
			return nil
		case PairDenied:
			return errPairDenied
		}
	}
	return errPairNoOne
}
