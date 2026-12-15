package domain

import (
	"slices"
	"time"
)

// Vigencia é o intervalo semiaberto [Inicio, Fim) em que débitos podem ser
// autorizados. Fim é obrigatório: sem ele o consentimento nunca expiraria.
type Vigencia struct {
	Inicio time.Time
	Fim    time.Time
}

// Evento é uma entrada da trilha de auditoria. Na criação, De é vazio.
type Evento struct {
	Operacao Operacao
	De       Estado
	Para     Estado
	Instante time.Time
}

// DadosConsentimento reúne o que o recebedor propõe e o pagador vai confirmar.
type DadosConsentimento struct {
	ID                  string
	PagadorID           string
	RecebedorID         string
	ValorMaximoCentavos int64
	Periodicidade       Periodicidade
	// IntervaloDias só se aplica a PeriodicidadePersonalizada; nas demais é zero.
	IntervaloDias int
	Vigencia      Vigencia
}

// Consentimento é a autorização do pagador para débitos recorrentes de um
// recebedor. Os campos são privados para que o estado só mude pelas
// transições permitidas, sempre deixando rastro na trilha.
type Consentimento struct {
	dados  DadosConsentimento
	estado Estado
	trilha []Evento
}

// Novo valida os dados e cria o consentimento em PENDENTE.
func Novo(dados DadosConsentimento, agora time.Time) (*Consentimento, error) {
	agora = agora.UTC()
	dados.Vigencia.Inicio = dados.Vigencia.Inicio.UTC()
	dados.Vigencia.Fim = dados.Vigencia.Fim.UTC()
	if err := validar(dados, agora); err != nil {
		return nil, err
	}
	c := &Consentimento{dados: dados}
	c.registrar(OperacaoCriar, EstadoPendente, agora)
	return c, nil
}

func validar(dados DadosConsentimento, agora time.Time) error {
	switch {
	case dados.ID == "":
		return &ErroValidacao{Campo: "id", Motivo: "obrigatório"}
	case dados.PagadorID == "":
		return &ErroValidacao{Campo: "pagadorId", Motivo: "obrigatório"}
	case dados.RecebedorID == "":
		return &ErroValidacao{Campo: "recebedorId", Motivo: "obrigatório"}
	case dados.ValorMaximoCentavos <= 0:
		return &ErroValidacao{Campo: "valorMaximoCentavos", Motivo: "deve ser maior que zero"}
	case !dados.Periodicidade.Valida():
		return &ErroValidacao{Campo: "periodicidade", Motivo: "desconhecida"}
	case dados.Periodicidade == PeriodicidadePersonalizada && dados.IntervaloDias < 1:
		return &ErroValidacao{Campo: "intervaloDias", Motivo: "deve ser maior ou igual a 1 na periodicidade personalizada"}
	case dados.Periodicidade != PeriodicidadePersonalizada && dados.IntervaloDias != 0:
		return &ErroValidacao{Campo: "intervaloDias", Motivo: "só se aplica à periodicidade personalizada"}
	case dados.Vigencia.Inicio.IsZero():
		return &ErroValidacao{Campo: "vigencia.inicio", Motivo: "obrigatório"}
	case dados.Vigencia.Fim.IsZero():
		return &ErroValidacao{Campo: "vigencia.fim", Motivo: "obrigatório"}
	case !dados.Vigencia.Fim.After(dados.Vigencia.Inicio):
		return &ErroValidacao{Campo: "vigencia.fim", Motivo: "deve ser posterior ao início"}
	case !dados.Vigencia.Fim.After(agora):
		return &ErroValidacao{Campo: "vigencia.fim", Motivo: "vigência já encerrada"}
	}
	return nil
}

func (c *Consentimento) ID() string                   { return c.dados.ID }
func (c *Consentimento) PagadorID() string            { return c.dados.PagadorID }
func (c *Consentimento) RecebedorID() string          { return c.dados.RecebedorID }
func (c *Consentimento) ValorMaximoCentavos() int64   { return c.dados.ValorMaximoCentavos }
func (c *Consentimento) Periodicidade() Periodicidade { return c.dados.Periodicidade }
func (c *Consentimento) IntervaloDias() int           { return c.dados.IntervaloDias }
func (c *Consentimento) Vigencia() Vigencia           { return c.dados.Vigencia }
func (c *Consentimento) Estado() Estado               { return c.estado }

// Trilha devolve uma cópia, para que quem lê não consiga reescrever a auditoria.
func (c *Consentimento) Trilha() []Evento { return slices.Clone(c.trilha) }

// Clonar devolve uma cópia independente; usado por repositórios para não
// compartilhar memória entre quem lê e quem grava.
func (c *Consentimento) Clonar() *Consentimento {
	return &Consentimento{dados: c.dados, estado: c.estado, trilha: slices.Clone(c.trilha)}
}

// Confirmar registra o aceite do pagador: PENDENTE -> ATIVO.
func (c *Consentimento) Confirmar(agora time.Time) error {
	if c.estado != EstadoPendente {
		return c.recusar(OperacaoConfirmar, "só um consentimento pendente pode ser confirmado")
	}
	return c.transitarDentroDaVigencia(OperacaoConfirmar, EstadoAtivo, agora)
}

// Revogar encerra o consentimento por iniciativa de uma das partes:
// PENDENTE -> REVOGADO (recusa antes do aceite) ou ATIVO -> REVOGADO.
func (c *Consentimento) Revogar(agora time.Time) error {
	if c.estado.Final() {
		return c.recusar(OperacaoRevogar, "estado final")
	}
	return c.transitarDentroDaVigencia(OperacaoRevogar, EstadoRevogado, agora)
}

// Expirar registra o fim da vigência: PENDENTE ou ATIVO -> EXPIRADO.
// O bloqueio de débito não depende desta chamada (ver AutorizarDebito);
// ela existe para que a expiração apareça na trilha.
func (c *Consentimento) Expirar(agora time.Time) error {
	if c.estado.Final() {
		return c.recusar(OperacaoExpirar, "estado final")
	}
	agora = agora.UTC()
	if !c.vencido(agora) {
		return c.recusar(OperacaoExpirar, "vigência ainda não encerrada")
	}
	c.registrar(OperacaoExpirar, EstadoExpirado, agora)
	return nil
}

// AutorizarDebito diz se um débito do valor informado pode ser feito no
// instante informado. Não altera o consentimento. A vigência é checada mesmo
// em ATIVO, de modo que um consentimento vencido bloqueia débitos ainda que
// Expirar não tenha sido chamado. É a última barreira antes do débito, por
// isso também confere o valor contra o máximo autorizado.
func (c *Consentimento) AutorizarDebito(agora time.Time, valorCentavos int64) error {
	switch c.estado {
	case EstadoPendente:
		return ErrConsentimentoPendente
	case EstadoRevogado:
		return ErrConsentimentoRevogado
	case EstadoExpirado:
		return ErrConsentimentoExpirado
	}
	agora = agora.UTC()
	if c.vencido(agora) {
		return ErrConsentimentoExpirado
	}
	if agora.Before(c.dados.Vigencia.Inicio) {
		return ErrForaDaVigencia
	}
	return c.ValidarValor(valorCentavos)
}

// ValidarValor confere um valor de cobrança contra o máximo autorizado.
// A agenda usa a mesma regra ao gerar cobranças, para que um valor acima do
// limite seja rejeitado antes de chegar ao débito.
func (c *Consentimento) ValidarValor(valorCentavos int64) error {
	if valorCentavos <= 0 {
		return &ErroValidacao{Campo: "valorCentavos", Motivo: "deve ser maior que zero"}
	}
	if valorCentavos > c.dados.ValorMaximoCentavos {
		return ErrValorAcimaDoLimite
	}
	return nil
}

// Confirmar ou revogar depois do fim seria registrar na trilha um evento
// sobre uma autorização que já não vale; o caminho correto é Expirar.
func (c *Consentimento) transitarDentroDaVigencia(operacao Operacao, para Estado, agora time.Time) error {
	agora = agora.UTC()
	if c.vencido(agora) {
		return c.recusar(operacao, "vigência encerrada; o consentimento deve ser expirado")
	}
	c.registrar(operacao, para, agora)
	return nil
}

func (c *Consentimento) vencido(agora time.Time) bool {
	return !agora.Before(c.dados.Vigencia.Fim)
}

func (c *Consentimento) recusar(operacao Operacao, motivo string) error {
	return &ErroTransicao{Operacao: operacao, Estado: c.estado, Motivo: motivo}
}

func (c *Consentimento) registrar(operacao Operacao, para Estado, agora time.Time) {
	c.trilha = append(c.trilha, Evento{Operacao: operacao, De: c.estado, Para: para, Instante: agora})
	c.estado = para
}
