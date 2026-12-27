package config

import "testing"

func FuzzValidateCORSOrigin(f *testing.F) {
	seeds := []string{
		"",
		"*",
		"https://dash.example.com",
		"http://localhost:3000",
		"https://dash.example.com/",
		"https://dash.example.com/path?q=1#frag",
		"https://user:pass@dash.example.com",
		"ftp://dash.example.com",
		"://broken",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(_ *testing.T, origin string) {
		_ = ValidateCORSOrigin(origin)
	})
}
