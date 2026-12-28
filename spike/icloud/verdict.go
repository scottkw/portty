package main

import (
	"errors"
	"time"
)

type slot struct {
	Mac, Mode, Nonce string
	Issued           int64
	Echo             string
}

func (s slot) String() string { return "" }

func parseSlot(string) (slot, error) { return slot{}, errors.New("not written") }

func answer(own slot, _ string) slot { return own }

type read struct {
	At         time.Time
	Slot       string
	Entitled   bool
	OSStatus   int
	SyncFailed bool
}

type result struct {
	State            string
	Seconds, Minutes int
	Nonce            string
	StaleEcho        bool
}

func verdict(map[string]time.Time, []read, string, time.Time, time.Time) result { return result{} }
