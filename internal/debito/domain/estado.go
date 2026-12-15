package domain

// Estado é a fase do débito de uma cobrança.
type Estado string

const (
	EstadoAgendado    Estado = "AGENDADO"
	EstadoProcessando Estado = "PROCESSANDO"
	EstadoConcluido   Estado = "CONCLUIDO"
	EstadoRecusado    Estado = "RECUSADO"
	EstadoExpirado    Estado = "EXPIRADO"
)

// Final indica que o débito não volta a ser enviado ao processador.
func (e Estado) Final() bool {
	return e == EstadoConcluido || e == EstadoRecusado || e == EstadoExpirado
}

// Resultado é o desfecho de uma tentativa.
type Resultado string

const (
	ResultadoSucesso          Resultado = "SUCESSO"
	ResultadoRecusaDefinitiva Resultado = "RECUSA_DEFINITIVA"
	ResultadoFalhaTemporaria  Resultado = "FALHA_TEMPORARIA"
	// ResultadoBloqueada: o consentimento não autorizou; o processador não foi chamado.
	ResultadoBloqueada Resultado = "BLOQUEADA_PELO_CONSENTIMENTO"
	// ResultadoIndeterminado: o processador não respondeu (erro ou timeout) e
	// não se sabe se o débito saiu. Não há retentativa automática.
	ResultadoIndeterminado Resultado = "INDETERMINADO"
)

// Motivo explica o resultado. Todos os motivos são fictícios.
type Motivo string

const (
	MotivoSaldoInsuficiente         Motivo = "SALDO_INSUFICIENTE"
	MotivoIndisponibilidadeSimulada Motivo = "INDISPONIBILIDADE_SIMULADA"
	MotivoContaEncerradaFicticia    Motivo = "CONTA_ENCERRADA_FICTICIA"
	MotivoConsentimentoNaoAutoriza  Motivo = "CONSENTIMENTO_NAO_AUTORIZA"
	MotivoResultadoDesconhecido     Motivo = "RESULTADO_DESCONHECIDO"
	MotivoTentativasEsgotadas       Motivo = "TENTATIVAS_ESGOTADAS"
	MotivoJanelaEncerrada           Motivo = "JANELA_ENCERRADA"
)

// Operacao identifica o que provocou um evento na trilha.
type Operacao string

const (
	OperacaoAgendar            Operacao = "AGENDAR"
	OperacaoIniciarTentativa   Operacao = "INICIAR_TENTATIVA"
	OperacaoBloquearTentativa  Operacao = "BLOQUEAR_TENTATIVA"
	OperacaoRegistrarResultado Operacao = "REGISTRAR_RESULTADO"
	OperacaoExpirar            Operacao = "EXPIRAR"
)
