package textnorm

import "testing"

func TestNormalize(t *testing.T) {
	if got := Normalize("Criação de AUDIÊNCIA"); got != "criacao de audiencia" {
		t.Fatalf("Normalize = %q", got)
	}
}

func TestSlugify(t *testing.T) {
	if got := Slugify("Criar audiência!"); got != "criar-audiencia" {
		t.Fatalf("Slugify = %q", got)
	}
}

func TestFirstSentence(t *testing.T) {
	cases := map[string]string{
		"Cria audiência. Requer id.": "Cria audiência",
		"Linha um\nlinha dois":       "Linha um",
		"  Sem ponto  ":              "Sem ponto",
		"":                           "",
	}
	for in, want := range cases {
		if got := FirstSentence(in); got != want {
			t.Errorf("FirstSentence(%q) = %q, want %q", in, got, want)
		}
	}
}
