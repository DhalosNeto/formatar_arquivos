// Package revistas guarda, em YAML, as exigências de cada revista conferível.
//
// Vive na raiz do módulo, como rulesets/, por causa do go:embed: quem edita
// uma revista edita um arquivo deste diretório, sem tocar em Go.
package revistas

import "embed"

// Arquivos são os YAML embutidos no binário.
//
//go:embed *.yaml
var Arquivos embed.FS
