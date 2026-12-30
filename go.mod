module dayzmanager

go 1.23

// What the releases are built with; the go command fetches it by itself.
// Not 1.26.0 or 1.26.1: on Windows their UDP reads write into foreign memory
// (see util.ReadUDP), and later ones close holes in net/http and crypto/tls.
toolchain go1.26.12

// Go 1.23 reads Windows junctions as irregular files and stops resolving
// them; DayZ Launcher links !Workshop mods that way. Keep the old behaviour.
godebug winsymlink=0

require (
	github.com/ebitengine/purego v0.10.0
	github.com/jchv/go-webview2 v0.0.0-20260205173254-56598839c808
	golang.org/x/sys v0.0.0-20210218145245-beda7e5e158e
)

require github.com/jchv/go-winloader v0.0.0-20250406163304-c1995be93bd1 // indirect
