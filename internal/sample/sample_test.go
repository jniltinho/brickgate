package sample

import "testing"

func TestDocument(t *testing.T) {
	d := Document()
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	n := map[string]int{}
	for _, o := range d.Objects {
		n[string(o.Kind)]++
	}
	if n["host"]+n["network"]+n["network_group"] != 600 || n["service"]+n["service_group"] != 200 || n["rule"] != 100 {
		t.Error(n)
	}
}
