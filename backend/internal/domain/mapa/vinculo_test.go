package mapa

import (
	"errors"
	"slices"
	"testing"
)

// Os tópicos que o mapa marca no cronograma. Como pode quebrar (M27):
//   - a importação marca o tópico que só tem a palavra dentro de outra ("ITIL"
//     não é "UTILIZAR"), ou deixa de marcar por causa de caixa e acento;
//   - escolher na tela um tópico que não é da matéria é aceito, e o mapa fica
//     apontando para um assunto que o cronograma nunca mostra;
//   - o mesmo tópico escolhido duas vezes vira dois, ou a ordem da escolha
//     embaralha a da ementa.

func TestTemasCitados_SoOsTopicosQueCitamUmTermo(t *testing.T) {
	m := Mapa{Reconhecer: []string{"COBIT", "ISO/IEC 38500"}}
	temas := []string{
		"Governança de TI: estratégia e alinhamento",
		"Boas práticas e modelos de referência: COBIT 2019, ITIL v4 e ISO/IEC 38500:2024",
		"Cobit na prática",     // caixa não conta
		"Utilizar o Cobitário", // a palavra dentro de outra não conta
	}

	got := m.TemasCitados(temas)
	want := []string{temas[1], temas[2]}

	if !slices.Equal(got, want) {
		t.Fatalf("TemasCitados = %q, quer %q", got, want)
	}
}

func TestTemasCitados_SemReconhecerNaoMarcaNada(t *testing.T) {
	if got := (Mapa{}).TemasCitados([]string{"COBIT"}); len(got) != 0 {
		t.Fatalf("sem termos, nenhum tópico; veio %q", got)
	}
}

func TestEscolherTemas_NaOrdemDaMateriaSemRepetir(t *testing.T) {
	daMateria := []string{"Gestão de serviços", "Portfólio", "Continuidade"}

	got, err := EscolherTemas([]string{"Continuidade", " Gestão de serviços ", "Continuidade"}, daMateria)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"Gestão de serviços", "Continuidade"}; !slices.Equal(got, want) {
		t.Fatalf("EscolherTemas = %q, quer %q", got, want)
	}
}

func TestEscolherTemas_TopicoQueNaoEDaMateria(t *testing.T) {
	_, err := EscolherTemas([]string{"Portfólio", "Redes"}, []string{"Portfólio"})
	if !errors.Is(err, ErrTemaForaDaMateria) {
		t.Fatalf("erro = %v, quer ErrTemaForaDaMateria", err)
	}
}

func TestEscolherTemas_NenhumEAMateriaInteira(t *testing.T) {
	got, err := EscolherTemas(nil, []string{"Portfólio"})
	if err != nil || len(got) != 0 {
		t.Fatalf("EscolherTemas(nil) = %q, %v; quer vazio, sem erro", got, err)
	}
}

// O tópico que volta de uma exportação noutra ementa (M34). Como pode quebrar:
//   - a mesma ementa cortada de outro jeito ("A; B" num tópico só aqui, dois
//     tópicos lá) faz o vínculo se perder;
//   - um ponto final ou a caixa diferente basta para não achar;
//   - o tópico curto casa com dois da ementa, e o mapa vai para o errado.
func TestTemaCorrespondente_NaEmentaCortadaDeOutroJeito(t *testing.T) {
	daMateria := []string{
		"Testes de software: unitários, de integração; testes automatizados",
		"Revisão de código e refatoração",
		"dívida técnica.",
		"princípios SOLID, DRY, KISS e YAGNI",
		"Redes: DNS e DHCP",
		"Serviços de diretório: DNS interno",
	}

	casos := []struct {
		tema, quer string
		acha       bool
	}{
		{"Revisão de código e refatoração", "Revisão de código e refatoração", true},
		{"testes automatizados", "Testes de software: unitários, de integração; testes automatizados", true},
		{"Dívida técnica", "dívida técnica.", true},
		{"principais princípios SOLID, DRY, KISS e YAGNI", "princípios SOLID, DRY, KISS e YAGNI", true},
		// "DNS" está em dois tópicos: nenhum é escolhido no chute.
		{"DNS", "", false},
		{"Crase", "", false},
	}

	for _, c := range casos {
		got, ok := TemaCorrespondente(c.tema, daMateria)
		if got != c.quer || ok != c.acha {
			t.Errorf("TemaCorrespondente(%q) = %q, %v; quer %q, %v", c.tema, got, ok, c.quer, c.acha)
		}
	}
}

// Os tópicos do vínculo que a ementa ainda tem. Como pode quebrar (B11):
//   - juntar "Spring Boot" com outros tópicos num só ("Framework Spring; Spring
//     Boot") solta o mapa que estava ligado a ele;
//   - um tópico que só contém o texto de outro ("APIs REST e JSON Web Tokens")
//     herda o mapa de "JSON", que foi apagado — juntar é por ponto e vírgula, e
//     só a parte inteira conta;
//   - o tópico juntado aparece duas vezes quando o mapa cobria dois dos que
//     foram juntados, ou a ordem do vínculo embaralha a da ementa.

func TestTemasVivos_OTopicoJuntadoContinuaComOMapa(t *testing.T) {
	daMateria := []string{"Java", "Framework Spring; Spring Cloud; Spring Boot", "Docker"}

	got := TemasVivos([]string{"Docker", "spring boot", "Spring Cloud"}, daMateria)
	want := []string{daMateria[1], "Docker"}

	if !slices.Equal(got, want) {
		t.Fatalf("TemasVivos = %q, quer %q", got, want)
	}
}

func TestTemasVivos_SoAParteInteiraDoTopicoJuntado(t *testing.T) {
	daMateria := []string{"APIs REST, OpenAPI/Swagger e JSON Web Tokens (JWT)", "Banco de dados; PostgreSQL"}

	if got := TemasVivos([]string{"JSON", "Postgre"}, daMateria); len(got) != 0 {
		t.Fatalf("nenhum dos dois é parte inteira de um tópico; veio %q", got)
	}
}

func TestTemasVivos_OTopicoQueSaiuDaEmenta(t *testing.T) {
	if got := TemasVivos([]string{"Redes"}, []string{"Java"}); len(got) != 0 {
		t.Fatalf("o tópico apagado não vale mais; veio %q", got)
	}
}
