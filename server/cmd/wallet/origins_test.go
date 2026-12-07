package main

import (
	"slices"
	"testing"
)

func TestLocalOriginsAreExactAndDevelopmentIsOptIn(t *testing.T) {
	for _, dev := range []bool{false, true} {
		origins, err := localOrigins("127.0.0.1:43001", dev, 43002)
		if err != nil {
			t.Fatal(err)
		}
		for _, origin := range []string{"http://127.0.0.1:43001", "http://localhost:43001"} {
			if !slices.Contains(origins, origin) {
				t.Errorf("missing %s", origin)
			}
		}
		for _, origin := range []string{"http://127.0.0.1:43002", "http://localhost:43002"} {
			if slices.Contains(origins, origin) != dev {
				t.Errorf("dev=%v origin=%s", dev, origin)
			}
		}
		for _, origin := range []string{"https://localhost:43001", "http://localhost:43003", "http://rebind.invalid:43001", "null"} {
			if slices.Contains(origins, origin) {
				t.Errorf("unexpected origin %s", origin)
			}
		}
	}
	for _, address := range []string{"0.0.0.0:8787", "192.0.2.1:8787", "invalid"} {
		if _, err := localOrigins(address, false, 5173); err == nil {
			t.Fatalf("accepted %s", address)
		}
	}
	if _, err := localOrigins("[::1]:43001", false, 5173); err != nil {
		t.Fatal(err)
	}
	for _, port := range []int{0, 65536} {
		if _, err := localOrigins("127.0.0.1:43001", true, port); err == nil {
			t.Fatal("invalid port")
		}
	}
}
