// Copyright (c) 2026 Aristarh Ucolov.
package types

import "testing"

func TestGroupUsageSrc(t *testing.T) {
	const src = `<prototype>
	<group name="Empty" lootmax="1" />
	<!-- <group name="Bare"><usage name="Old" /></group> -->
	<group name="Bare">
		<usage name="Town" />
	</group>
	<group name="Full" lootmax="10">
		<container name="ground" />
	</group>
</prototype>
`
	for _, c := range []struct {
		group string
		there bool
		n     int
	}{{"Bare", true, 1}, {"Full", true, 0}, {"Empty", false, 0}, {"Nothing", false, 0}} {
		if list, ok := GroupUsages(src, c.group); ok != c.there || len(list) != c.n {
			t.Errorf("%s: %v %v", c.group, list, ok)
		}
	}
	for _, group := range []string{"Bare", "Full"} {
		on, ok := SetGroupUsageSrc(src, group, "SeasonalEvent", true)
		if list, _ := GroupUsages(on, group); !ok || len(list) == 0 || list[0] != "SeasonalEvent" {
			t.Fatalf("%s: not added: %v\n%s", group, ok, on)
		}
		if _, again := SetGroupUsageSrc(on, group, "SeasonalEvent", true); again {
			t.Errorf("%s: added twice", group)
		}
		if off, ok := SetGroupUsageSrc(on, group, "SeasonalEvent", false); !ok || off != src {
			t.Errorf("%s: not taken back:\n%s", group, off)
		}
	}
	if _, ok := SetGroupUsageSrc(src, "Empty", "SeasonalEvent", true); ok {
		t.Error("a group without a body was changed")
	}
}
