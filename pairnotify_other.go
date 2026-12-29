//go:build !linux

package main

import "errors"

func notifyPairing(PairAsk, <-chan struct{}) (allow, answered bool, err error) {
	return false, false, errors.New("no desktop notifications on this system")
}
