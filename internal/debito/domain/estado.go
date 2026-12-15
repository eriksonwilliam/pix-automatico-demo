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
	// ResultadoIndeterminado: o processador não respondeu (erro ou timeout) ou
	// o resultado não foi registrado, e não se sabe se o débito saiu. Resolve-se
	// reenviando a mesma chave (dentro da janela) ou consultando-a (depois).
	ResultadoIndeterminado Resultado = "INDETERMINADO"
	// ResultadoNaoRecebido: a consulta depois da janela não encontrou a chave.
	// Se o TTL não cobrir a consulta, ela pode ter chegado e vencido.
	ResultadoNaoRecebido Resultado = "NAO_RECEBIDO_PELO_PROCESSADOR"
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
	MotivoChaveNaoEncontrada        Motivo = "CHAVE_NAO_ENCONTRADA"
)

// Operacao identifica o que provocou um evento na trilha.
type Operacao string

const (
	OperacaoAgendar             Operacao = "AGENDAR"
	OperacaoIniciarTentativa    Operacao = "INICIAR_TENTATIVA"
	OperacaoBloquearTentativa   Operacao = "BLOQUEAR_TENTATIVA"
	OperacaoRegistrarResultado  Operacao = "REGISTRAR_RESULTADO"
	OperacaoExpirar             Operacao = "EXPIRAR"
	OperacaoRetomarTentativa    Operacao = "RETOMAR_TENTATIVA"
	OperacaoResolverPorConsulta Operacao = "RESOLVER_POR_CONSULTA"
)
