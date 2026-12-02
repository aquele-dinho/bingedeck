package room

import "testing"

func TestSanitizeName(t *testing.T) {
	cases := map[string]string{
		"  Ana  ":         "Ana",
		"Bia\x00\x07 <b>": "Bia <b>",
		"a" + string(rune(0x200b)) + "b" + string(rune(0xfeff)) + "c": "abc",
		"muitos     espaços\n\tjuntos":                                "muitos espaços juntos",
		"Nome Muito Comprido Demais Mesmo":                            "Nome Muito Comprido Dema",
		"":                                                            "",
		"\x00\x01":                                                    "",
	}
	for in, want := range cases {
		if got := SanitizeName(in); got != want {
			t.Errorf("SanitizeName(%q) = %q, esperado %q", in, got, want)
		}
	}
}

func TestRoomIDs(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 2000; i++ {
		id := newRoomID()
		if !ValidRoomID(id) {
			t.Fatalf("id inválido %q", id)
		}
		if seen[id] {
			t.Fatalf("id repetido %q", id)
		}
		seen[id] = true
	}
	for _, bad := range []string{"", "abc", "AAAAAAAAAA", "../../etc/", "aaaaaaaaa1", "aaaaaaaaaaa"} {
		if ValidRoomID(bad) {
			t.Errorf("%q aceito", bad)
		}
	}
}
