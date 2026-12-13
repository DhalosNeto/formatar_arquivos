import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'

import { chaveDocumentosDaSessao } from '../api/documentos'
import {
  formatarDocumento,
  listarPerfis,
  obterFormatado,
  type ArquivosFormatados,
  type Etapa,
} from '../api/formatacao'
import { margemAntesDeExpirar } from './PreviewDeDocumento'

const ROTULO_DA_ETAPA: Record<Etapa, string> = {
  analisando: 'Analisando o documento…',
  formatando: 'Formatando…',
}

const BOTAO =
  'flex min-h-11 w-full items-center justify-center rounded-lg px-4 text-sm font-semibold transition active:scale-[0.97]'
const PRINCIPAL = `${BOTAO} bg-indigo-700 text-white hover:bg-indigo-800 aria-disabled:opacity-60`
const SECUNDARIO = `${BOTAO} border border-slate-300 bg-white text-slate-800 hover:bg-slate-50`

// Fora do componente: a referência estável foca uma vez, na montagem. O React
// ignora autoFocus em links.
const focar = (elemento: HTMLElement | null) => elemento?.focus()

interface FormatacaoProps {
  documentoId: string
  /** Avisa a página quando há (ou deixa de haver) resultado para mostrar. */
  aoConcluir?: (arquivos: ArquivosFormatados | null) => void
}

/** Escolha do perfil, formatação e download. Monte com `key` no id do documento. */
export function FormatacaoDeDocumento({ documentoId, aoConcluir }: FormatacaoProps) {
  const [escolhido, setEscolhido] = useState('')
  const [etapa, setEtapa] = useState<Etapa>('analisando')
  const clienteDeConsultas = useQueryClient()
  const perfis = useQuery({ queryKey: ['perfis-de-formatacao'], queryFn: listarPerfis })
  const perfilId = escolhido || perfis.data?.[0]?.id || ''

  const formatacao = useMutation({
    mutationFn: (id: string) => formatarDocumento(documentoId, id, setEtapa),
    onSettled: () => clienteDeConsultas.invalidateQueries({ queryKey: chaveDocumentosDaSessao }),
  })

  const arquivos = useQuery({
    queryKey: ['formatado', documentoId, formatacao.variables],
    queryFn: () => obterFormatado(documentoId, formatacao.variables ?? ''),
    enabled: formatacao.isSuccess,
    // Mesma renovação do preview: a URL assinada vence.
    staleTime: (consulta) => margemAntesDeExpirar(consulta.state.data?.expira_em),
    refetchInterval: (consulta) => margemAntesDeExpirar(consulta.state.data?.expira_em),
  })

  const pronto = formatacao.isSuccess ? (arquivos.data ?? null) : null
  useEffect(() => {
    aoConcluir?.(pronto)
    return () => aoConcluir?.(null)
  }, [pronto, aoConcluir])

  if (perfis.isPending) {
    return <p className="text-sm text-slate-600">Carregando perfis…</p>
  }
  if (!perfilId) {
    return (
      <p role="alert" className="text-sm font-medium text-red-700">
        {perfis.error?.message ?? 'nenhum perfil de formatação disponível'}
      </p>
    )
  }

  const erro = formatacao.error ?? arquivos.error
  const nomeDoPerfil = perfis.data?.find((perfil) => perfil.id === formatacao.variables)?.nome

  return (
    <div className="space-y-3">
      <fieldset
        disabled={formatacao.isPending}
        className="space-y-2 rounded-xl border border-slate-200 bg-white p-4"
      >
        <legend className="sr-only">Perfil de formatação</legend>
        <p aria-hidden="true" className="font-semibold text-slate-900">
          Para onde vai o artigo?
        </p>
        {perfis.data?.map((perfil) => (
          <label
            key={perfil.id}
            className="flex min-h-11 cursor-pointer gap-3 rounded-lg border border-slate-200 p-3 text-sm text-slate-800 has-checked:border-indigo-700 has-checked:bg-indigo-50"
          >
            <input
              type="radio"
              name="perfil"
              className="mt-0.5 size-5 shrink-0 accent-indigo-700"
              value={perfil.id}
              checked={perfil.id === perfilId}
              onChange={() => {
                setEscolhido(perfil.id)
                formatacao.reset()
              }}
            />
            {perfil.nome}
          </label>
        ))}
      </fieldset>

      {/* Sempre no DOM: região viva criada junto com o texto não é anunciada. */}
      <div aria-live="polite" className="space-y-3">
      {formatacao.isPending && (
        <div className="entra space-y-2 text-sm text-slate-700">
          <p>{ROTULO_DA_ETAPA[etapa]}</p>
          <div className="h-2 overflow-hidden rounded-full bg-slate-200">
            <div className="anda h-full w-2/5 bg-indigo-700" />
          </div>
        </div>
      )}

      {erro && (
        <p role="alert" className="entra text-sm font-medium text-red-700">
          {erro.message}. Seu arquivo continua salvo.
        </p>
      )}

      {pronto && (
        <div className="entra space-y-1 rounded-xl border border-slate-200 bg-white p-4 text-sm text-slate-700">
          <p className="font-semibold text-green-800">Pronto</p>
          <p>Aplicado: {nomeDoPerfil}.</p>
          <p className="pt-1 font-semibold text-slate-900">Confira você</p>
          <ul className="list-disc pl-5">
            <li>Citações e referências, que não são conferidas.</li>
            <li>A capa, se houver: ela sai numerada.</li>
            <li>Cabeçalho ou rodapé que você já tinha: ficam como estavam.</li>
          </ul>
        </div>
      )}
      </div>

      {/* No celular a ação principal fica ao alcance do polegar. */}
      <div className="space-y-2 bg-slate-50 py-2 max-lg:sticky max-lg:bottom-0">
        {pronto ? (
          <>
            {/* Quem acionou "Formatar" pelo teclado continua na ação seguinte. */}
            <a className={PRINCIPAL} href={pronto.url} ref={focar}>
              Baixar DOCX
            </a>
            {pronto.url_pdf && (
              <a className={SECUNDARIO} href={pronto.url_pdf} target="_blank" rel="noopener noreferrer">
                Abrir PDF
              </a>
            )}
          </>
        ) : (
          <button
            type="button"
            className={PRINCIPAL}
            // aria-disabled, e não disabled: o botão desabilitado perde o foco.
            aria-disabled={formatacao.isPending}
            onClick={() => {
              if (!formatacao.isPending) formatacao.mutate(perfilId)
            }}
          >
            {formatacao.isPending ? 'Formatando…' : erro ? 'Tentar de novo' : 'Formatar'}
          </button>
        )}
      </div>
    </div>
  )
}
