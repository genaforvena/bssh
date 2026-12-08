package netfile

import "testing"

func TestParse(t *testing.T) {
	n, err := Parse("home.net", "# my network\nalpha local\n\nbeta  user@beta.example\n")
	if err != nil {
		t.Fatal(err)
	}
	if n.Name != "home" {
		t.Errorf("Name = %q, want home", n.Name)
	}
	want := []Machine{{Name: "alpha"}, {Name: "beta", Host: "user@beta.example"}}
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

func TestParseErrors(t *testing.T) {
	for name, text := range map[string]string{
		"empty":           "",
		"one field":       "alpha\n",
		"three":           "alpha local extra\n",
		"slash":           "al/pha local\n",
		"shell semicolon": "x;id local\n",
		"shell dollar":    "x$(id) local\n",
		"backtick":        "x`id` local\n",
		"quote":           "x'id local\n",
		"dotdot":          ".. local\n",
		"duplicate":       "alpha local\nalpha beta\n",
		"only comment":    "# nothing\n",
	} {
		if _, err := Parse("n.net", text); err == nil {
			t.Errorf("%s: Parse accepted %q", name, text)
		}
	}
}
