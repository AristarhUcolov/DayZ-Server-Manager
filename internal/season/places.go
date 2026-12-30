// Copyright (c) 2026 Aristarh Ucolov.
//
// Places for the Christmas trees on a map that ships none: an open spot in the
// middle of its towns. mapgrouppos.xml knows every building with loot; roads,
// fences and trees it does not, so the admin gets to see the places on the map
// and can move them.
package season

import (
	"math"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"

	"dayzmanager/internal/types"
)

type house struct {
	x, y, z float64
	town    bool
}

var reGroupPos = regexp.MustCompile(`<group\s+name="([^"]+)"\s+pos="\s*(-?[\d.]+)\s+(-?[\d.]+)\s+(-?[\d.]+)`)

func (m *Mission) houses() []house {
	src, ok := types.ReadSource(filepath.Join(m.dir, "mapgrouppos.xml"))
	if !ok || m.proto == nil {
		return nil
	}
	towns := map[string]bool{}
	var name string
	for _, g := range reGroupUsages.FindAllStringSubmatch(m.proto.text, -1) {
		if g[1] != "" {
			name = g[1]
		} else if g[2] == "Town" || g[2] == "Village" {
			towns[name] = true
		}
	}
	var out []house
	for _, g := range reGroupPos.FindAllStringSubmatch(src, -1) {
		x, e1 := strconv.ParseFloat(g[2], 64)
		y, e2 := strconv.ParseFloat(g[3], 64)
		z, e3 := strconv.ParseFloat(g[4], 64)
		if e1 == nil && e2 == nil && e3 == nil {
			out = append(out, house{x, y, z, towns[g[1]]})
		}
	}
	return out
}

const (
	townCell  = 200.0 // the grid the towns are found on, metres
	townApart = 900.0 // two trees are at least this far from each other
	roomFor   = 14.0  // free ground around a tree, building centres
)

// townPlaces picks up to n open spots, one a town, the biggest towns first.
func (m *Mission) townPlaces(n int) []types.SpawnPos {
	all := m.houses()
	type cell struct{ x, z int }
	count := map[cell]int{}
	at := map[cell][]house{}
	of := func(x, z float64) cell { return cell{int(math.Floor(x / townCell)), int(math.Floor(z / townCell))} }
	for _, h := range all {
		c := of(h.x, h.z)
		at[c] = append(at[c], h)
		if h.town {
			count[c]++
		}
	}
	around := func(c cell) []house {
		var out []house
		for dx := -1; dx <= 1; dx++ {
			for dz := -1; dz <= 1; dz++ {
				out = append(out, at[cell{c.x + dx, c.z + dz}]...)
			}
		}
		return out
	}
	type town struct {
		c cell
		n int
	}
	var towns []town
	for c := range count {
		t := town{c, 0}
		for dx := -1; dx <= 1; dx++ {
			for dz := -1; dz <= 1; dz++ {
				t.n += count[cell{c.x + dx, c.z + dz}]
			}
		}
		if t.n >= 5 {
			towns = append(towns, t)
		}
	}
	sort.Slice(towns, func(i, j int) bool {
		a, b := towns[i], towns[j]
		if a.n != b.n {
			return a.n > b.n
		}
		if a.c.x != b.c.x {
			return a.c.x < b.c.x
		}
		return a.c.z < b.c.z
	})
	var out []types.SpawnPos
	for _, t := range towns {
		if len(out) == n {
			break
		}
		near := around(t.c)
		x, z, ok := openSpot(near)
		if !ok {
			continue
		}
		far := true
		for _, p := range out {
			far = far && math.Hypot(p.X-x, p.Z-z) >= townApart
		}
		if far {
			out = append(out, types.SpawnPos{X: x, Z: z})
		}
	}
	return out
}

// openSpot is the free and level ground closest to the middle of the houses.
func openSpot(near []house) (float64, float64, bool) {
	var mx, mz, k float64
	for _, h := range near {
		if h.town {
			mx, mz, k = mx+h.x, mz+h.z, k+1
		}
	}
	if k == 0 {
		return 0, 0, false
	}
	mx, mz = math.Round(mx/k), math.Round(mz/k)
	best, bx, bz := math.MaxFloat64, 0.0, 0.0
	for dx := -140.0; dx <= 140; dx += 4 {
		for dz := -140.0; dz <= 140; dz += 4 {
			d := math.Hypot(dx, dz)
			if d >= best {
				continue
			}
			x, z := mx+dx, mz+dz
			free := math.MaxFloat64
			lo, hi, by := math.MaxFloat64, -math.MaxFloat64, 0
			for _, h := range near {
				r := math.Hypot(h.x-x, h.z-z)
				free = math.Min(free, r)
				if r < 45 {
					lo, hi, by = math.Min(lo, h.y), math.Max(hi, h.y), by+1
				}
			}
			if free < roomFor || by < 2 || hi-lo > 6 {
				continue
			}
			best, bx, bz = d, x, z
		}
	}
	return bx, bz, best < math.MaxFloat64
}
