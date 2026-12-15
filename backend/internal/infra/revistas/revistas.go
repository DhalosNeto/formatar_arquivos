// Package revistas lê as exigências de revista de arquivos YAML.
package revistas

import (
	"bytes"
	"io/fs"
	"path"

	"gopkg.in/yaml.v3"

	"github.com/daniel-halos/formatador/internal/domain/conferencia"
	"github.com/daniel-halos/formatador/internal/infra/errors"
)

// TamanhoMaximoBytes é o teto de um arquivo de revista, checado antes de
// qualquer parsing.
const TamanhoMaximoBytes = 16384

// Carregar lê todo *.yaml do diretório raiz do sistema de arquivos e monta o
// catálogo. Campo desconhecido, arquivo grande ou revista inválida derrubam a
// subida: erro de dado não pode virar conferência errada em silêncio.
// Erros não ecoam o conteúdo do arquivo.
func Carregar(sistema fs.FS) (*conferencia.Catalogo, error) {
	nomes, err := fs.Glob(sistema, "*.yaml")
	if err != nil {
		return nil, errors.Envolver(err, "listar revistas")
	}
	if len(nomes) == 0 {
		return nil, errors.NovoErroValidacao("revista", "nenhuma revista encontrada")
	}
	var revistas []conferencia.Revista
	for _, nome := range nomes {
		conteudo, err := fs.ReadFile(sistema, nome)
		if err != nil {
			return nil, errors.Envolver(err, "ler revista "+nome)
		}
		revista, err := lerRevista(conteudo)
		if err != nil {
			return nil, errors.NovoErroValidacao("revista", "arquivo "+path.Base(nome)+" inválido")
		}
		revistas = append(revistas, revista)
	}
	return conferencia.NovoCatalogo(revistas)
}

func lerRevista(conteudo []byte) (conferencia.Revista, error) {
	var revista conferencia.Revista
	if len(conteudo) == 0 || len(conteudo) > TamanhoMaximoBytes {
		return revista, errors.NovoErroValidacao("revista", "tamanho inválido")
	}
	decodificador := yaml.NewDecoder(bytes.NewReader(conteudo))
	decodificador.KnownFields(true)
	if err := decodificador.Decode(&revista); err != nil {
		return conferencia.Revista{}, errors.NovoErroValidacao("revista", "yaml inválido")
	}
	return revista, nil
}
