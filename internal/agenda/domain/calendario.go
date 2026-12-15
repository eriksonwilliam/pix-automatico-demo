package domain

import "time"

// Feriado é uma data sem expediente. Nesta demo todos os feriados são
// fictícios; não há calendário bancário real.
type Feriado struct {
	Data time.Time
	Nome string
}

// Calendario decide o que é dia útil: segunda a sexta, exceto feriados.
type Calendario struct {
	feriados map[string]string
}

func NovoCalendario(feriados []Feriado) Calendario {
	porData := make(map[string]string, len(feriados))
	for _, feriado := range feriados {
		porData[DataCivil(feriado.Data).Format(time.DateOnly)] = feriado.Nome
	}
	return Calendario{feriados: porData}
}

func (c Calendario) EhDiaUtil(data time.Time) bool {
	dia := DataCivil(data)
	if dia.Weekday() == time.Saturday || dia.Weekday() == time.Sunday {
		return false
	}
	_, feriado := c.feriados[dia.Format(time.DateOnly)]
	return !feriado
}

// ProximoDiaUtil devolve a própria data, se for dia útil, ou o primeiro dia
// útil seguinte.
func (c Calendario) ProximoDiaUtil(data time.Time) time.Time {
	dia := DataCivil(data)
	for !c.EhDiaUtil(dia) {
		dia = dia.AddDate(0, 0, 1)
	}
	return dia
}

// DataCivil reduz um instante ao seu dia em UTC, representado à meia-noite.
// Toda a agenda trabalha com dias, não com horários.
func DataCivil(instante time.Time) time.Time {
	utc := instante.UTC()
	return time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
}
