package config

import "testing"

// FuzzParse checks that arbitrary TOML never panics the loader.
func FuzzParse(f *testing.F) {
	f.Add([]byte(""))
	f.Add([]byte("[server]\nbind = \"127.0.0.1:0\"\n"))
	f.Add([]byte("[cache]\ndir = \"/x\"\nmax_entry_bytes = -1\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Parse(data)
	})
}
