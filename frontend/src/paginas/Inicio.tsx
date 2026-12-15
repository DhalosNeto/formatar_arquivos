import { useState } from 'react'

import type { DocumentoEnviado } from '../api/documentos'
import type { ArquivosFormatados } from '../api/formatacao'
import { ConferenciaDeRevista } from '../componentes/ConferenciaDeRevista'
import { EnvioDeDocumento } from '../componentes/EnvioDeDocumento'
import { FormatacaoDeDocumento } from '../componentes/FormatacaoDeDocumento'
import { ListaDeDocumentos } from '../componentes/ListaDeDocumentos'
import { PreviewDeDocumento, QuadroDePdf } from '../componentes/PreviewDeDocumento'

const ETAPAS = ['1. Arquivo', '2. Revista ou norma', '3. Conferir e baixar']

function Etapas({ atual }: { atual: number }) {
  return (
    <ol aria-label="Etapas" className="flex gap-2 text-sm font-semibold">
      {ETAPAS.map((nome, indice) => (
        <li
          key={nome}
          aria-current={indice === atual ? 'step' : undefined}
          className={`flex-1 border-t-4 pt-2 transition-colors ${
            indice < atual
              ? 'border-green-800 text-green-800'
              : indice === atual
                ? 'border-indigo-700 text-indigo-700'
                : 'border-slate-200 text-slate-600'
          }`}
        >
          {nome}
        </li>
      ))}
    </ol>
  )
}

/** Página inicial: enviar, escolher o perfil, conferir e baixar. */
export function Inicio() {
  const [documento, setDocumento] = useState<DocumentoEnviado | null>(null)
  const [formatado, setFormatado] = useState<ArquivosFormatados | null>(null)
  const atual = formatado ? 2 : documento ? 1 : 0

  return (
    <main className="mx-auto w-full max-w-6xl px-4 py-8 sm:px-6">
      <header className="mb-6 space-y-3">
        <h1 className="text-2xl font-semibold text-slate-900">Formatador Acadêmico</h1>
        <p className="text-slate-600">
          Envie o artigo, escolha a revista, baixe formatado. O texto não muda.
        </p>
        <Etapas atual={atual} />
      </header>

      {/* Sem documento o envio ocupa a largura toda; depois vai para a coluna
          lateral e a pré-visualização fica com o espaço. */}
      <div
        className={
          documento ? 'grid items-start gap-6 lg:grid-cols-[24rem_minmax(0,1fr)]' : 'mx-auto max-w-3xl'
        }
      >
        <section className="space-y-4">
          <EnvioDeDocumento onEnviado={setDocumento} compacto={documento !== null} />
          {documento && (
            <FormatacaoDeDocumento
              key={documento.id}
              documentoId={documento.id}
              aoConcluir={setFormatado}
            />
          )}
          {documento && <ConferenciaDeRevista key={`conferencia-${documento.id}`} documentoId={documento.id} />}
          <ListaDeDocumentos />
        </section>

        {documento && (
          <section className="entra space-y-3">
            <h2 className="text-lg font-medium text-slate-800">
              {formatado?.url_pdf ? 'Documento formatado' : 'Original'}
            </h2>
            {formatado?.url_pdf ? (
              <QuadroDePdf url={formatado.url_pdf} titulo="Pré-visualização do documento formatado" />
            ) : (
              <PreviewDeDocumento documentoId={documento.id} temPreview={documento.tem_preview} />
            )}
          </section>
        )}
      </div>
    </main>
  )
}
