package terminal

import "testing"

func TestPromptVariants(t *testing.T) {
	cases := []struct{ name, seq, want string }{
		{"cha", "❯ \x1b[3Gd", "❯ d"},
		{"cup", "❯ \x1b[1;3Hd", "❯ d"},
		{"inverse cursor", "❯ \x1b[7m \x1b[27m\x1b[2G\x1b[1;3Hd", "❯ d"},
		{"vs16", "❯\uFE0F \x1b[3Gd", "❯️ d"},
		{"erase line then CHA", "Quantidade\x1b[2K\x1b[1G❯ d", "❯ d"},
		{"ech", "Quantidade\x1b[1G❯ \x1b[10X", "❯"},
		{"el after cursor", "❯ Quant\x1b[3G\x1b[K", "❯"},
	}
	for _, c := range cases {
		eng := NewEngine(40, 5, 100)
		_, _ = eng.Write([]byte(c.seq))
		if got := rowText(eng, 0); got != c.want {
			t.Errorf("%s: got %q want %q cur=%d", c.name, got, c.want, eng.Snapshot().CursorX)
		}
	}
}
