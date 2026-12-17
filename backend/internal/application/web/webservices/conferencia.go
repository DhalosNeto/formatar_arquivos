package webservices

import (
	"context"
	"io"

	"github.com/google/uuid"

	"github.com/daniel-halos/formatador/internal/application/web/webmodel"
	"github.com/daniel-halos/formatador/internal/domain/conferencia"
	documentoservice "github.com/daniel-halos/formatador/internal/domain/documento/service"
	"github.com/daniel-halos/formatador/internal/domain/vo"
	"github.com/daniel-halos/formatador/internal/infra/errors"
)

const campoRevista = "revista"

// LeitorObjetos é a porta de leitura do arquivo original.
type LeitorObjetos interface {
	Obter(ctx context.Context, chave vo.ChaveStorage) (io.ReadCloser, error)
}

// ExtratorDeTexto devolve o texto de um DOCX, um parágrafo por item.
type ExtratorDeTexto func(docx []byte) ([]string, error)

// ServicoConferencia compara um documento com as exigências de uma revista.
type ServicoConferencia struct {
	catalogo   *conferencia.Catalogo
	documentos *documentoservice.Servico
	leitor     LeitorObjetos
	extrair    ExtratorDeTexto
	limite     *LimiteSimultaneo
}

// NovoServicoConferencia monta o serviço de conferência.
func NovoServicoConferencia(
	catalogo *conferencia.Catalogo,
	documentos *documentoservice.Servico,
	leitor LeitorObjetos,
	extrair ExtratorDeTexto,
	limite *LimiteSimultaneo,
) (*ServicoConferencia, error) {
	if catalogo == nil {
		return nil, errors.NovoErroArgumentoNulo("catalogo")
	}
	if documentos == nil {
		return nil, errors.NovoErroArgumentoNulo("documentos")
	}
	if leitor == nil {
		return nil, errors.NovoErroArgumentoNulo("leitor")
	}
	if extrair == nil {
		return nil, errors.NovoErroArgumentoNulo("extrair")
	}
	if limite == nil {
		return nil, errors.NovoErroArgumentoNulo("limite")
	}
	return &ServicoConferencia{catalogo: catalogo, documentos: documentos, leitor: leitor, extrair: extrair, limite: limite}, nil
}

// Revistas lista as revistas que podem ser conferidas.
func (s *ServicoConferencia) Revistas() []conferencia.Revista { return s.catalogo.Listar() }

// Conferir lê o documento do dono e devolve um veredito por regra. Não altera
// o arquivo.
func (s *ServicoConferencia) Conferir(
	ctx context.Context,
	dono vo.Dono,
	documentoID uuid.UUID,
	revista string,
) (webmodel.ConferenciaResposta, error) {
	var vazia webmodel.ConferenciaResposta
	exigencias, existe := s.catalogo.Obter(revista)
	if !existe {
		return vazia, errors.NovoErroValidacao(campoRevista, "revista desconhecida")
	}
	// A leitura escopada ao dono precede qualquer acesso ao arquivo.
	documento, err := s.documentos.Obter(ctx, dono, documentoID)
	if err != nil {
		return vazia, err
	}
	if documento.Formato != vo.FormatoDocx {
		return vazia, errors.NovoErroValidacao("formato", "apenas documentos docx podem ser conferidos")
	}

	// A vaga cobre leitura, extração e conferência: é aí que a memória cresce.
	// Fica depois das checagens de revista, dono e formato, para quem não pode
	// conferir não ocupar a fila.
	liberar, err := s.limite.Adquirir(ctx)
	if err != nil {
		return vazia, err
	}
	defer liberar()

	original, err := s.leitor.Obter(ctx, documento.ChaveStorage)
	if err != nil {
		return vazia, errors.Envolver(err, "ler o arquivo original")
	}
	defer func() { _ = original.Close() }()
	conteudo, err := io.ReadAll(io.LimitReader(original, documentoservice.TamanhoMaximoPadraoBytes))
	if err != nil {
		return vazia, errors.Envolver(err, "ler o arquivo original")
	}

	paragrafos, err := s.extrair(conteudo)
	if err != nil {
		return vazia, err
	}
	return webmodel.ConferenciaResposta{Revista: exigencias, Achados: conferencia.Conferir(paragrafos, exigencias)}, nil
}
