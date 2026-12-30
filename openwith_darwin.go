package main

import "errors"

var errOpenInTest = errors.New("refusing to ask macOS for an app from a test binary")

func defaultTextApp() (string, error) { return "", nil }

func appInfo(app string) (name, bundle string, err error) { return "", "", nil }

func openInApp(app, file string) error { return nil }
