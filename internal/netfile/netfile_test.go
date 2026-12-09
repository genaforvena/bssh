package netfile

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	n, err := Parse("home.net", "# my network\nalpha local\n\nbeta  user@beta.example\n")
	if err != nil {
		t.Fatal(err)
	}
	if n.Name != "home" {
		t.Errorf("Name = %q, want home", n.Name)
	}
	want := []Machine{
		{Name: "alpha", Host: "local", Kind: Local},
		{Name: "beta", Host: "user@beta.example", Kind: SSH},
	}
	if len(n.Machines) != len(want) {
		t.Fatalf("Machines = %v, want %v", n.Machines, want)
	}
	for i := range want {
		if n.Machines[i] != want[i] {
			t.Errorf("Machines[%d] = %v, want %v", i, n.Machines[i], want[i])
		}
	}
	if !n.Machines[0].Local() || n.Machines[1].Local() {
		t.Errorf("Local() wrong: %v %v", n.Machines[0].Local(), n.Machines[1].Local())
	}
}

func TestParseLightAndADB(t *testing.T) {
	n, err := Parse("home.net", "alpha local\nrouter 192.0.2.1 light\nphone adb:R58M1234\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []Machine{
		{Name: "alpha", Host: "local", Kind: Local},
		{Name: "router", Host: "192.0.2.1", Kind: Light},
		{Name: "phone", Host: "adb:R58M1234", Kind: Light, ADB: "R58M1234"},
	}
	if len(n.Machines) != len(want) {
		t.Fatalf("Machines = %v, want %v", n.Machines, want)
	}
	for i := range want {
		if n.Machines[i] != want[i] {
			t.Errorf("Machines[%d] = %v, want %v", i, n.Machines[i], want[i])
		}
	}
	if got := n.Machines[1].SSHDest(); got != "192.0.2.1" {
		t.Errorf("SSHDest of a light ssh member = %q", got)
	}
	if got := n.Machines[2].SSHDest(); got != "" {
		t.Errorf("SSHDest of an adb member = %q, want empty", got)
	}
	if !n.Machines[1].Light() || n.Machines[0].Light() {
		t.Errorf("Light() wrong: %v %v", n.Machines[0].Light(), n.Machines[1].Light())
	}
}

func TestParseErrors(t *testing.T) {
	for name, text := range map[string]string{
		"empty":           "",
		"one field":       "alpha\n",
		"three":           "alpha local extra\n",
		"light word":      "alpha local light\n",
		"not light":       "alpha 192.0.2.1 heavy\n",
		"light twice":     "alpha 192.0.2.1 light light\n",
		"slash":           "al/pha local\n",
		"shell semicolon": "x;id local\n",
		"shell dollar":    "x$(id) local\n",
		"backtick":        "x`id` local\n",
		"quote":           "x'id local\n",
		"dotdot":          ".. local\n",
		"duplicate":       "alpha local\nalpha beta\n",
		"only comment":    "# nothing\n",
		"option host":     "alpha -oProxyCommand=x\n",
		"adb no serial":   "phone adb:\n",
		"adb colon":       "phone adb:1:2\n",
	} {
		if _, err := Parse("n.net", text); err == nil {
			t.Errorf("%s: Parse accepted %q", name, text)
		}
	}
}

func TestApplySkip(t *testing.T) {
	n, err := Parse("home.net", "alpha local\nbeta 192.0.2.1\nrouter 192.0.2.1 light\nphone adb:R58M1234\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		list         string
		skipped, unk []string
	}{
		{"", nil, nil},
		{"phone", []string{"phone"}, nil},
		{"phone,beta", []string{"beta", "phone"}, nil},               // network order, not list order
		{" beta , gamma ,beta", []string{"beta"}, []string{"gamma"}}, // spaces, repeats, unknown once
		{"gamma,delta", nil, []string{"gamma", "delta"}},
	} {
		skipped, unknown := n.ApplySkip(tc.list)
		if strings.Join(skipped, ",") != strings.Join(tc.skipped, ",") ||
			strings.Join(unknown, ",") != strings.Join(tc.unk, ",") {
			t.Errorf("ApplySkip(%q) = %v, %v; want %v, %v", tc.list, skipped, unknown, tc.skipped, tc.unk)
		}
	}
}
