package webservices

import (
	"context"
	"strconv"

	"github.com/google/uuid"

	"github.com/daniel-halos/formatador/internal/application/web/webmodel"
	"github.com/daniel-halos/formatador/internal/domain/cdm"
	documentoservice "github.com/daniel-halos/formatador/internal/domain/documento/service"
	"github.com/daniel-halos/formatador/internal/domain/job/consulta"
	"github.com/daniel-halos/formatador/internal/domain/job/criacao"
	jobentity "github.com/daniel-halos/formatador/internal/domain/job/entity"
	"github.com/daniel-halos/formatador/internal/domain/vo"
	"github.com/daniel-halos/formatador/internal/infra/errors"
)

// mensagemSemEstrutura é fixa: nunca cita id nem conteúdo do documento.
const mensagemSemEstrutura = "o documento ainda não foi analisado"

// espacoIdempotenciaAnalise nomeia o espaço de nomes UUIDv5 das chaves de
// idempotência de análise. Qualquer UUID constante serve; o que importa é ser
// estável entre execuções — é ele que faz "analisar o mesmo documento duas
// vezes" produzir a mesma chave e, por consequência, o mesmo job.
var espacoIdempotenciaAnalise = uuid.MustParse("6f9b4a2e-1c3d-4f5a-8b7e-2d9c0a1b3e4f")

// ServicoAnalise orquestra o disparo da análise estrutural e a leitura do CDM.
//
// É um tipo separado de ServicoDocumento de propósito: análise depende da
// criação de jobs, e ServicoDocumento não tem por que ganhar essa dependência
// para atender upload, preview e listagem.
type ServicoAnalise struct {
	documentos *documentoservice.Servico
	jobs       *criacao.Servico
	consultas  *consulta.Servico
}

// NovoServicoAnalise monta o serviço de análise.
func NovoServicoAnalise(documentos *documentoservice.Servico, jobs *criacao.Servico, consultas *consulta.Servico) (*ServicoAnalise, error) {
	if documentos == nil {
		return nil, errors.NovoErroArgumentoNulo("documentos")
	}
	if jobs == nil {
		return nil, errors.NovoErroArgumentoNulo("jobs")
	}
	if consultas == nil {
		return nil, errors.NovoErroArgumentoNulo("consultas")
	}
	return &ServicoAnalise{documentos: documentos, jobs: jobs, consultas: consultas}, nil
}

// Analisar enfileira a análise estrutural do documento e devolve o job.
//
// A chave de idempotência é DERIVADA do id do documento e da GERAÇÃO (número
// de jobs analisar terminais), não recebida do cliente: sem isso, um duplo
// clique viraria dois jobs concorrentes analisando o mesmo documento. Enquanto
// a análise não é terminal a geração não muda e o POST devolve o mesmo job;
// depois de terminal, a geração sobe e nasce um job NOVO (reanálise).
// consultas.ListarDoDocumento já é escopada ao dono: documento alheio é 404.
//
// ATOMICIDADE: contar e criar não são atômicos. Dois POSTs concorrentes leem a
// mesma geração, geram a mesma chave, e o ON CONFLICT (documento_id, chave) de
// postgres/job.go torna isso idempotente.
func (s *ServicoAnalise) Analisar(ctx context.Context, dono vo.Dono, documentoID uuid.UUID) (webmodel.JobResposta, error) {
	existentes, err := s.consultas.ListarDoDocumento(ctx, dono, documentoID)
	if err != nil {
		return webmodel.JobResposta{}, err
	}
	geracao := 0
	for _, existente := range existentes {
		if existente.Tipo == jobentity.TipoAnalisar && existente.Status.Terminal() {
			geracao++
		}
	}
	job, err := s.jobs.Criar(ctx, dono, criacao.DadosNovoJob{
		DocumentoID:       documentoID,
		Tipo:              jobentity.TipoAnalisar,
		ChaveIdempotencia: chaveIdempotenciaAnalise(documentoID, geracao),
	})
	if err != nil {
		return webmodel.JobResposta{}, err
	}
	return paraJobResposta(job), nil
}

// chaveIdempotenciaAnalise deriva uma chave estável por (documento, geração).
// UUIDv5 é determinístico: a mesma dupla produz sempre a mesma chave.
//
// ASSIMETRIA DELIBERADA: a geração 0 NÃO leva sufixo e reproduz byte a byte a
// chave anterior ao recorte. Sem isso, um job analisar pendente/executando no
// momento do deploy não casaria com a chave do próximo POST e o documento
// ganharia uma segunda análise concorrente. Sufixo incondicional não quebra
// nenhum caso de geração >= 1, só reabre essa janela.
func chaveIdempotenciaAnalise(documentoID uuid.UUID, geracao int) uuid.UUID {
	nome := "analisar:" + documentoID.String()
	if geracao > 0 {
		nome += ":" + strconv.Itoa(geracao)
	}
	return uuid.NewSHA1(espacoIdempotenciaAnalise, []byte(nome))
}

// ObterEstrutura devolve o CDM do documento, escopado ao dono.
//
// Documento ainda sem CDM é CONFLITO, não ausência: o recurso existe, só não
// está pronto — mesma postura de URLPreview para documento sem preview.
func (s *ServicoAnalise) ObterEstrutura(ctx context.Context, dono vo.Dono, documentoID uuid.UUID) (webmodel.EstruturaResposta, error) {
	documento, err := s.documentos.Obter(ctx, dono, documentoID)
	if err != nil {
		return webmodel.EstruturaResposta{}, err
	}
	if len(documento.CDM) == 0 {
		return webmodel.EstruturaResposta{}, errors.NovoErroConflito(mensagemSemEstrutura)
	}

	indice, err := cdm.Desserializar(documento.CDM)
	if err != nil {
		return webmodel.EstruturaResposta{}, cdm.ErroIndiceCorrompido(err)
	}

	return paraEstruturaResposta(indice), nil
}

func paraJobResposta(job jobentity.Job) webmodel.JobResposta {
	return webmodel.JobResposta{
		ID:           job.ID,
		DocumentoID:  job.DocumentoID,
		Tipo:         job.Tipo.String(),
		Status:       job.Status.String(),
		Progresso:    job.Progresso,
		Erro:         job.Erro,
		CriadoEm:     job.CriadoEm,
		IniciadoEm:   job.IniciadoEm,
		FinalizadoEm: job.FinalizadoEm,
	}
}

func paraEstruturaResposta(indice cdm.Indice) webmodel.EstruturaResposta {
	blocos := make([]webmodel.BlocoResposta, 0, len(indice.Blocos))
	for _, bloco := range indice.Blocos {
		blocos = append(blocos, webmodel.BlocoResposta{
			Papel:       bloco.Papel.String(),
			Nivel:       bloco.Papel.Nivel(),
			TextoResumo: bloco.TextoResumo,
			Confianca:   bloco.Confianca,
			Origem:      bloco.Origem.String(),
			RefXML:      bloco.RefXML,
		})
	}
	revisoes := make([]webmodel.RevisaoEstruturaResposta, 0, len(indice.Revisoes))
	for _, revisao := range indice.Revisoes {
		var papel *webmodel.PapelSugeridoResposta
		if revisao.PapelSugerido != nil {
			papel = &webmodel.PapelSugeridoResposta{Nome: revisao.PapelSugerido.String(), Nivel: revisao.PapelSugerido.Nivel()}
		}
		revisoes = append(revisoes, webmodel.RevisaoEstruturaResposta{RefXML: revisao.RefXML, PapelSugerido: papel, Confianca: revisao.Confianca, Acao: revisao.Acao, Motivo: revisao.Motivo})
	}
	return webmodel.EstruturaResposta{Versao: indice.Versao, Blocos: blocos, Revisoes: revisoes}
}
