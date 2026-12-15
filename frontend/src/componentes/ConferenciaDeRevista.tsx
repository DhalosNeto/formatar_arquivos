import { useMutation, useQuery } from '@tanstack/react-query'
import { useState } from 'react'

import { conferirDocumento, listarRevistas, type Achado } from '../api/conferencia'

// A situação é dita por extenso: cor sozinha não informa.
const SITUACAO: Record<Achado['situacao'], { rotulo: string; cor: string }> = {
  nao_cumpre: { rotulo: 'Não cumpre', cor: 'text-red-700' },
  verificar: { rotulo: 'Verifique', cor: 'text-amber-800' },
  cumpre: { rotulo: 'Cumpre', cor: 'text-green-800' },
}
const ORDEM = Object.keys(SITUACAO)

/** Confere o documento contra as regras de uma revista. Monte com `key` no id. */
export function ConferenciaDeRevista({ documentoId }: { documentoId: string }) {
  const [escolhida, setEscolhida] = useState('')
  const revistas = useQuery({ queryKey: ['revistas'], queryFn: listarRevistas })
  const conferencia = useMutation({
    mutationFn: (revista: string) => conferirDocumento(documentoId, revista),
  })
  const revista = escolhida || revistas.data?.[0]?.slug || ''

  if (!revista) {
    return revistas.error ? (
      <p role="alert" className="text-sm font-medium text-red-700">
        {revistas.error.message}
      </p>
    ) : null
  }

  return (
    <div className="space-y-3 rounded-xl border border-slate-200 bg-white p-4">
      <label className="block space-y-1 font-semibold text-slate-900">
        Regras da revista
        <select
          className="min-h-11 w-full rounded-lg border border-slate-300 bg-white px-3 text-sm font-normal"
          value={revista}
          onChange={(evento) => {
            setEscolhida(evento.target.value)
            conferencia.reset()
          }}
        >
          {revistas.data?.map((opcao) => (
            <option key={opcao.slug} value={opcao.slug}>
              {opcao.nome}
            </option>
          ))}
        </select>
      </label>
      <button
        type="button"
        className="flex min-h-11 w-full items-center justify-center rounded-lg border border-indigo-700 bg-white px-4 text-sm font-semibold text-indigo-700 transition hover:bg-indigo-50 active:scale-[0.97] aria-disabled:opacity-60"
        aria-disabled={conferencia.isPending}
        onClick={() => {
          if (!conferencia.isPending) conferencia.mutate(revista)
        }}
      >
        {conferencia.isPending ? 'Conferindo…' : 'Conferir'}
      </button>

      <div aria-live="polite" className="space-y-2 text-sm">
        {conferencia.error && (
          <p role="alert" className="entra font-medium text-red-700">
            {conferencia.error.message}
          </p>
        )}
        {conferencia.data && (
          <>
            <ul className="entra space-y-2">
              {conferencia.data.achados
                .toSorted((a, b) => ORDEM.indexOf(a.situacao) - ORDEM.indexOf(b.situacao))
                .map((achado) => (
                  <li key={achado.regra} className="break-words text-slate-700">
                    <p className={`font-semibold ${SITUACAO[achado.situacao].cor}`}>
                      {SITUACAO[achado.situacao].rotulo}: {achado.titulo}
                    </p>
                    {achado.detalhe && <p>{achado.detalhe}</p>}
                  </li>
                ))}
            </ul>
            <p className="text-slate-600">
              Não são conferidos: figuras, autoria, formato das referências e os dados das tabelas.
            </p>
          </>
        )}
      </div>
    </div>
  )
}
