package domain

// Estado é a fase do consentimento no seu ciclo de vida.
type Estado string

const (
	EstadoPendente Estado = "PENDENTE"
	EstadoAtivo    Estado = "ATIVO"
	EstadoRevogado Estado = "REVOGADO"
	EstadoExpirado Estado = "EXPIRADO"
)

// Final indica que nenhuma operação tira o consentimento deste estado.
func (e Estado) Final() bool {
	return e == EstadoRevogado || e == EstadoExpirado
}

// Operacao identifica o que provocou um evento na trilha de auditoria.
type Operacao string

const (
	OperacaoCriar     Operacao = "CRIAR"
	OperacaoConfirmar Operacao = "CONFIRMAR"
	OperacaoRevogar   Operacao = "REVOGAR"
	OperacaoExpirar   Operacao = "EXPIRAR"
)
