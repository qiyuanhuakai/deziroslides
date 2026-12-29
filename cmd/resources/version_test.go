package main

import "testing"

func TestProductVersion(t *testing.T) {
	for tag, want := range map[string][4]uint16{
		"0.5.0-rc.1":  {0, 5, 0, 1},
		"0.5.0-rc.10": {0, 5, 0, 10},
		"0.5.0":       {0, 5, 0, 65535},
	} {
		if got := versionNumbers(tag); got != want {
			t.Fatal(tag, got)
		}
	}
}
