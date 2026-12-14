package ugc

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFilterNormalizationAndBoundaries(t *testing.T) {
	f, err := New([]string{"bad", "café"})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		text string
		want bool
	}{
		{"case folded", "That is BAD", true},
		{"NFKC normalized", "ＣＡＦÉ", true},
		{"punctuation substitution", "b.a-d", true},
		{"whitespace substitution", "b a d", true},
		{"underscore substitution", "b_a_d", true},
		{"plain term", "a bad idea", true},
		{"allowed substring", "badge", false},
		{"allowed longer word", "notbadminton", false},
		{"letter boundary", "badger", false},
		{"digit boundary", "bad2", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := f.Rejects(tt.text); got != tt.want {
				t.Fatalf("Rejects(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}

func TestFilterEvasionsAndInnocentWords(t *testing.T) {
	f, err := New([]string{"ass", "anal", "cock", "shit", "fuck*", "blow job"})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		text string
		want bool
	}{
		{"what a SHIT day", true},
		{"shits", true},
		{"shiiiiit", true},
		{"fuuuck", true},
		{"sh1t", true},
		{"$hit", true},
		{"a$$", true},
		{"@ss", true},
		{"s h i t", true},
		{"f.u.c.k", true},
		{"fucking", true},
		{"fucker", true},
		{"blowjob", true},
		{"blow job", true},
		{"great snatch and clean and jerk today", false},
		{"Hip Thrust", false},
		{"hips cocked to the side", false},
		{"assisted pull-up", false},
		{"Cossack squat", false},
		{"class", false},
		{"assess", false},
		{"Shiitake and rice", false},
		{"pulled 455 lb", false},
		{"t:117", false},
		{"was an al dente pasta", false},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			if got := f.Rejects(tt.text); got != tt.want {
				t.Fatalf("Rejects(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}

func TestLoad(t *testing.T) {
	t.Run("missing environment variable", func(t *testing.T) {
		t.Setenv(PathEnv, "")
		if _, err := LoadFromEnv(); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("unreadable file", func(t *testing.T) {
		t.Setenv(PathEnv, filepath.Join(t.TempDir(), "missing"))
		if _, err := LoadFromEnv(); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("invalid UTF-8", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "deny.txt")
		if err := os.WriteFile(path, []byte{0xff}, 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv(PathEnv, path)
		if _, err := LoadFromEnv(); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("comments blanks and empty list", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "deny.txt")
		if err := os.WriteFile(path, []byte("  # reviewed\n\n\t"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv(PathEnv, path)
		if _, err := LoadFromEnv(); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("loads normalized terms", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "deny.txt")
		if err := os.WriteFile(path, []byte("# reviewed\n ＢＡＤ \n"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv(PathEnv, path)
		f, err := LoadFromEnv()
		if err != nil {
			t.Fatal(err)
		}
		if !f.Rejects("bad") {
			t.Fatal("normalized deny term did not match")
		}
	})
}
