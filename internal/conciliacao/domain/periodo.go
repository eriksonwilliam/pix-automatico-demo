package domain

import (
	"time"

	agenda "github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/domain"
	consentimento "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
)

// Periodo é um intervalo de competências, com as duas pontas incluídas.
type Periodo struct {
	inicio time.Time
	fim    time.Time
}

func NovoPeriodo(inicio, fim time.Time) (Periodo, error) {
	if inicio.IsZero() || fim.IsZero() {
		return Periodo{}, &consentimento.ErroValidacao{Campo: "periodo", Motivo: "início e fim são obrigatórios"}
	}
	periodo := Periodo{inicio: agenda.DataCivil(inicio), fim: agenda.DataCivil(fim)}
	if periodo.fim.Before(periodo.inicio) {
		return Periodo{}, &consentimento.ErroValidacao{Campo: "periodo", Motivo: "fim anterior ao início"}
	}
	return periodo, nil
}

// Contem ignora a hora: compara só a data civil em UTC.
func (p Periodo) Contem(instante time.Time) bool {
	return entreDatas(instante, p.inicio, p.fim)
}

// String identifica o período; é a chave do relatório guardado.
func (p Periodo) String() string {
	return p.inicio.Format(time.DateOnly) + ":" + p.fim.Format(time.DateOnly)
}

func entreDatas(instante, inicio, fim time.Time) bool {
	data := agenda.DataCivil(instante)
	return !data.Before(agenda.DataCivil(inicio)) && !data.After(agenda.DataCivil(fim))
}
