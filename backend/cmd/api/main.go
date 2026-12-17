// Command api sobe o servidor HTTP do Formatador Acadêmico.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/daniel-halos/formatador/internal/application/web/webservices"
	"github.com/daniel-halos/formatador/internal/data/postgres"
	documentoservice "github.com/daniel-halos/formatador/internal/domain/documento/service"
	"github.com/daniel-halos/formatador/internal/domain/job/consulta"
	"github.com/daniel-halos/formatador/internal/domain/job/criacao"
	"github.com/daniel-halos/formatador/internal/domain/job/reenfileiramento"
	"github.com/daniel-halos/formatador/internal/infra/config"
	"github.com/daniel-halos/formatador/internal/infra/log"
	"github.com/daniel-halos/formatador/internal/infra/ooxml"
	"github.com/daniel-halos/formatador/internal/infra/pdfconv"
	infrarevistas "github.com/daniel-halos/formatador/internal/infra/revistas"
	"github.com/daniel-halos/formatador/internal/infra/storage"
	"github.com/daniel-halos/formatador/internal/infra/telemetry"
	"github.com/daniel-halos/formatador/internal/rotas/root"
	"github.com/daniel-halos/formatador/internal/rotas/root/webrotas/documentos"
	"github.com/daniel-halos/formatador/internal/rotas/root/webrotas/jobs"
	"github.com/daniel-halos/formatador/internal/rotas/root/webrotas/revistas"
	"github.com/daniel-halos/formatador/internal/rotas/root/webrotas/rulesets"
	"github.com/daniel-halos/formatador/internal/rotas/root/webrotas/saude"
	"github.com/daniel-halos/formatador/internal/servidor"
	revistasembutidas "github.com/daniel-halos/formatador/revistas"
)

// versao é sobrescrita na compilação via -ldflags.
var versao = "dev"

// prazoDesligamento é quanto tempo o servidor tem para terminar as requisições
// em andamento depois de receber SIGTERM.
const prazoDesligamento = 20 * time.Second

// conferenciasSimultaneas limita as conferências de revista em andamento no
// processo. Cada uma chega a ~1,8 GB de heap com texto no teto; o mem_limit do
// serviço api em deploy/docker-compose.yml é dimensionado a partir deste valor.
const conferenciasSimultaneas = 2

func main() {
	if err := executar(); err != nil {
		// O logger pode nem ter subido ainda, então este é o único lugar do
		// projeto que escreve direto no stderr.
		fmt.Fprintln(os.Stderr, "falha ao iniciar a api:", err)
		os.Exit(1)
	}
}

func executar() error {
	cfg, err := config.Carregar()
	if err != nil {
		return err
	}

	registrador := log.NovoPadrao(cfg.NivelLog)

	ctx, cancelar := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancelar()

	desligarTracing, err := telemetry.IniciarTracing(ctx, cfg.Telemetria.EndpointOTLP, cfg.Telemetria.NomeServico, cfg.Ambiente)
	if err != nil {
		return err
	}
	defer telemetry.Encerrar(context.Background(), desligarTracing)

	registradorMetricas := prometheus.NewRegistry()
	metricas := telemetry.NovasMetricas(registradorMetricas)

	gerenciador, err := postgres.NovoGerenciador(ctx, cfg.Postgres)
	if err != nil {
		return err
	}
	defer gerenciador.Fechar()

	clienteStorage, err := storage.NovoClienteS3(ctx, cfg.Storage)
	if err != nil {
		return err
	}

	conversor, err := pdfconv.NovoCliente(cfg.Conversor)
	if err != nil {
		return err
	}

	dependencias, err := montarDependencias(gerenciador, clienteStorage, conversor)
	if err != nil {
		return err
	}

	servidorHTTP := servidor.Novo(servidor.Opcoes{
		Config:       cfg,
		Metricas:     metricas,
		Registrador:  registradorMetricas,
		OrigensCORS:  cfg.OrigensCORS,
		Dependencias: dependencias,
	})

	registrador.Info("api iniciando",
		"porta", cfg.Porta,
		"ambiente", cfg.Ambiente,
		"versao", versao,
	)

	erroServidor := make(chan error, 1)
	go func() {
		if err := servidorHTTP.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			erroServidor <- err
		}
	}()

	select {
	case err := <-erroServidor:
		return err
	case <-ctx.Done():
		registrador.Info("sinal de desligamento recebido, encerrando")
		return encerrar(servidorHTTP)
	}
}

func encerrar(servidorHTTP *http.Server) error {
	ctx, cancelar := context.WithTimeout(context.Background(), prazoDesligamento)
	defer cancelar()
	return servidorHTTP.Shutdown(ctx)
}

// montarDependencias monta a árvore de serviços e controladores da API.
//
// Existe separada de executar por uma razão prática: executar cuida do CICLO
// DE VIDA do processo — configuração, sinal de desligamento, tracing, servidor
// — e isso é o que alguém procura ao investigar uma falha de partida. Com as
// oito construções de serviço no meio, esse ciclo ficava ilegível.
//
// Aqui não há decisão: é fiação. Toda escolha de comportamento mora nos
// serviços construídos.
func montarDependencias(
	gerenciador *postgres.Gerenciador,
	clienteStorage *storage.ClienteS3,
	conversor *pdfconv.Cliente,
) (root.Dependencias, error) {
	servicoDominio, err := documentoservice.NovoServico(
		gerenciador.Documentos(), documentoservice.TamanhoMaximoPadraoBytes)
	if err != nil {
		return root.Dependencias{}, err
	}

	servicoDocumento, err := webservices.NovoServicoDocumento(servicoDominio, clienteStorage, conversor)
	if err != nil {
		return root.Dependencias{}, err
	}

	servicoCriacaoJob, err := criacao.NovoServico(gerenciador.JobsCriacao(), servicoDominio)
	if err != nil {
		return root.Dependencias{}, err
	}

	servicoConsultaJob, err := consulta.NovoServico(gerenciador.JobsConsulta(), servicoDominio)
	if err != nil {
		return root.Dependencias{}, err
	}

	servicoAnalise, err := webservices.NovoServicoAnalise(servicoDominio, servicoCriacaoJob, servicoConsultaJob)
	if err != nil {
		return root.Dependencias{}, err
	}

	servicoReenfileiramento, err := reenfileiramento.NovoServico(gerenciador.JobsReenfileiramento(), servicoConsultaJob)
	if err != nil {
		return root.Dependencias{}, err
	}
	servicoJobs, err := webservices.NovoServicoJob(servicoConsultaJob, servicoReenfileiramento)
	if err != nil {
		return root.Dependencias{}, err
	}

	servicoDominioEstrutura, err := documentoservice.NovoServicoEstrutura(gerenciador.Estruturas())
	if err != nil {
		return root.Dependencias{}, err
	}
	servicoEstrutura, err := webservices.NovoServicoEstrutura(servicoDominioEstrutura)
	if err != nil {
		return root.Dependencias{}, err
	}

	servicoFormatacao, err := webservices.NovoServicoFormatacao(
		servicoDominio, servicoCriacaoJob, servicoConsultaJob, clienteStorage)
	if err != nil {
		return root.Dependencias{}, err
	}

	servicoCatalogo, err := webservices.NovoServicoCatalogo(gerenciador.RulesetsCatalogo())
	if err != nil {
		return root.Dependencias{}, err
	}

	catalogoRevistas, err := infrarevistas.Carregar(revistasembutidas.Arquivos)
	if err != nil {
		return root.Dependencias{}, err
	}
	limiteConferencias, err := webservices.NovoLimiteSimultaneo(conferenciasSimultaneas)
	if err != nil {
		return root.Dependencias{}, err
	}
	servicoConferencia, err := webservices.NovoServicoConferencia(catalogoRevistas, servicoDominio, clienteStorage,
		func(docx []byte) ([]string, error) {
			return ooxml.Paragrafos(bytes.NewReader(docx), int64(len(docx)))
		}, limiteConferencias)
	if err != nil {
		return root.Dependencias{}, err
	}

	return root.Dependencias{
		Revistas: revistas.NovoControlador(servicoConferencia),
		Saude: saude.NovoControlador(versao, gerenciador,
			storage.NovoVerificador(clienteStorage), pdfconv.NovoVerificador(conversor)),
		Documentos: documentos.NovoControlador(servicoDocumento, servicoAnalise, servicoEstrutura, servicoFormatacao),
		Jobs:       jobs.NovoControlador(servicoJobs),
		Rulesets:   rulesets.NovoControlador(servicoCatalogo),
		// Teto de transporte com folga sobre o teto de negócio: o multipart
		// carrega boundary e cabeçalhos além do arquivo, então cortar no valor
		// exato reprovaria upload legítimo no limite.
		TamanhoMaximoUploadBytes: documentoservice.TamanhoMaximoPadraoBytes + (1 << 20),
	}, nil
}
