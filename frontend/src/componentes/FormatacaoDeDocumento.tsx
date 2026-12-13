import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'

import { chaveDocumentosDaSessao } from '../api/documentos'
import { formatarDocumento, listarPerfis, obterFormatado, type Etapa } from '../api/formatacao'
import { margemAntesDeExpirar } from './PreviewDeDocumento'

const ROTULO_DA_ETAPA: Record<Etapa, string> = {
  analisando: 'Analisando o documento…',
  formatando: 'Formatando…',
}

const CLASSE_DO_LINK =
  'rounded-lg border border-slate-300 px-3 py-2 text-sm font-medium text-slate-800 hover:bg-slate-50'

/** Escolha do perfil, formatação e download. Monte com `key` no id do documento. */
export function FormatacaoDeDocumento({ documentoId }: { documentoId: string }) {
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

  if (perfis.isPending) {
    return <p className="text-sm text-slate-500">Carregando perfis…</p>
  }
  if (!perfilId) {
    return (
      <p role="alert" className="text-sm font-medium text-red-600">
        {perfis.error?.message ?? 'nenhum perfil de formatação disponível'}
      </p>
    )
  }

  const erro = formatacao.error ?? arquivos.error

  return (
    <div className="space-y-3 rounded-lg border border-slate-200 bg-white p-4">
      <label className="block space-y-1 text-sm font-medium text-slate-800">
        <span>Perfil de formatação</span>
        <select
          className="w-full rounded-lg border border-slate-300 px-2 py-2 font-normal"
          value={perfilId}
          disabled={formatacao.isPending}
          onChange={(evento) => {
            setEscolhido(evento.target.value)
            formatacao.reset()
          }}
        >
          {perfis.data?.map((perfil) => (
            <option key={perfil.id} value={perfil.id}>
              {perfil.nome}
            </option>
          ))}
        </select>
      </label>

      <p className="text-xs text-slate-500">
        O perfil aplica só parte da norma. Todas as páginas são numeradas, inclusive a capa, e um
        arquivo que já tenha cabeçalho ou rodapé fica como está. Citações e referências não são
        conferidas: revise o arquivo antes de entregar.
      </p>

      <button
        type="button"
        className="w-full rounded-lg bg-slate-900 px-3 py-2 text-sm font-medium text-white disabled:opacity-60"
        disabled={formatacao.isPending}
        onClick={() => formatacao.mutate(perfilId)}
      >
        {formatacao.isPending ? ROTULO_DA_ETAPA[etapa] : 'Formatar'}
      </button>

      {erro && (
        <p role="alert" className="text-sm font-medium text-red-600">
          {erro.message}
        </p>
      )}

      {formatacao.isSuccess && arquivos.data && (
        <div className="flex flex-wrap gap-2">
          <a className={CLASSE_DO_LINK} href={arquivos.data.url}>
            Baixar DOCX
          </a>
          {arquivos.data.url_pdf && (
            <a
              className={CLASSE_DO_LINK}
              href={arquivos.data.url_pdf}
              target="_blank"
              rel="noopener noreferrer"
            >
              Abrir PDF
            </a>
          )}
        </div>
      )}
    </div>
  )
}
