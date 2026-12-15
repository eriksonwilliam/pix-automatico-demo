package domain

// Periodicidade é a frequência das cobranças autorizadas. Nesta etapa ela é
// apenas registrada; o cálculo das próximas datas pertence à agenda.
type Periodicidade string

const (
	PeriodicidadeSemanal    Periodicidade = "SEMANAL"
	PeriodicidadeMensal     Periodicidade = "MENSAL"
	PeriodicidadeTrimestral Periodicidade = "TRIMESTRAL"
	PeriodicidadeSemestral  Periodicidade = "SEMESTRAL"
	PeriodicidadeAnual      Periodicidade = "ANUAL"
	// PeriodicidadePersonalizada repete a cada IntervaloDias dias.
	PeriodicidadePersonalizada Periodicidade = "PERSONALIZADA"
)

// Valida informa se a periodicidade é uma das reconhecidas.
func (p Periodicidade) Valida() bool {
	switch p {
	case PeriodicidadeSemanal, PeriodicidadeMensal, PeriodicidadeTrimestral,
		PeriodicidadeSemestral, PeriodicidadeAnual, PeriodicidadePersonalizada:
		return true
	}
	return false
}
