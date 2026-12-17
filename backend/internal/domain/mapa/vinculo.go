package mapa

import (
	"errors"
	"slices"
	"strings"
)

// ErrTemaForaDaMateria: o tópico escolhido não é um tópico da matéria.
var ErrTemaForaDaMateria = errors.New("o tópico escolhido não é desta matéria — recarregue a página e escolha de novo")

// Vinculo é um mapa ligado a uma matéria e os tópicos dela que ele cobre.
//
// Os tópicos vão pelo texto, como o cronograma os grava em cada atividade: a
// ementa não tem identidade estável (editar o concurso regrava os tópicos), e
// é pelo texto que a atividade diz de que assunto é. Sem tópico nenhum, o mapa
// vale para a matéria inteira — é o que eram os vínculos de antes da escolha.
type Vinculo struct {
	Mapa  Resumo
	Temas []string
}

// TemasCitados são os tópicos da matéria que citam um termo de `reconhecer`,
// na ordem da ementa: o que a importação marca sem perguntar. A palavra tem de
// aparecer inteira, sem caixa nem acento: "ITIL" não casa com "utilizar".
func (m Mapa) TemasCitados(temas []string) []string {
	var out []string

	for _, t := range temas {
		tema := " " + dobrar(t) + " "

		if slices.ContainsFunc(m.Reconhecer, func(termo string) bool {
			agulha := dobrar(termo)
			return agulha != "" && strings.Contains(tema, " "+agulha+" ")
		}) {
			out = append(out, t)
		}
	}

	return out
}

// EscolherTemas confere a escolha da tela contra a ementa da matéria e a
// devolve na ordem dela, sem repetição. Nenhum tópico é a matéria inteira.
func EscolherTemas(escolhidos, daMateria []string) ([]string, error) {
	quer := map[string]bool{}

	for _, e := range escolhidos {
		e = strings.TrimSpace(e)
		if !slices.Contains(daMateria, e) {
			return nil, ErrTemaForaDaMateria
		}

		quer[e] = true
	}

	out := []string{}

	for _, t := range daMateria {
		if quer[t] {
			out = append(out, t)
			delete(quer, t)
		}
	}

	return out, nil
}

// TemaCorrespondente acha na ementa o tópico que corresponde a um que veio de
// fora (a exportação de outra conta, ou de antes de o concurso ser recriado).
// O igual vale primeiro, sem caixa, acento nem pontuação; se não há, vale o
// tópico que contém o de fora, ou que está contido nele — a mesma ementa
// cortada de outro jeito ("A; B" num tópico só, ou em dois). Com mais de um
// candidato, nenhum: o mapa não vai para o tópico errado no chute.
func TemaCorrespondente(tema string, daMateria []string) (string, bool) {
	alvo := dobrar(tema)
	if alvo == "" {
		return "", false
	}

	for _, t := range daMateria {
		if dobrar(t) == alvo {
			return t, true
		}
	}

	var achados []string

	for _, t := range daMateria {
		d := dobrar(t)
		if d != "" && (strings.Contains(" "+d+" ", " "+alvo+" ") || strings.Contains(" "+alvo+" ", " "+d+" ")) {
			achados = append(achados, t)
		}
	}

	if len(achados) == 1 {
		return achados[0], true
	}

	return "", false
}

// TemasVivos são os tópicos do vínculo que a ementa ainda tem, na ordem dela.
//
// Juntar tópicos na edição do concurso troca "Spring Boot" por "Framework
// Spring; Spring Boot", e o vínculo guardado pelo texto perderia o mapa. Por
// isso um tópico da ementa vale também quando uma das partes dele, separadas
// por ponto e vírgula como a junção as deixa, é um tópico do vínculo. Só a
// parte inteira: um tópico que apenas contém a palavra ("JSON Web Tokens") não
// herda o mapa de um tópico que saiu ("JSON").
func TemasVivos(doVinculo, daMateria []string) []string {
	quer := map[string]bool{}
	for _, t := range doVinculo {
		quer[dobrar(t)] = true
	}

	out := []string{}

	for _, t := range daMateria {
		if slices.ContainsFunc(append([]string{t}, strings.Split(t, ";")...), func(parte string) bool {
			d := dobrar(parte)
			return d != "" && quer[d]
		}) {
			out = append(out, t)
		}
	}

	return out
}
