import { buscarNaApi } from './cliente'
import { obterDocumento } from './documentos'

export interface PerfilDeFormatacao {
  id: string
  nome: string
  versao: number
}

export interface Job {
  id: string
  status: 'pendente' | 'executando' | 'concluido' | 'falhou' | 'cancelado'
}

export interface ArquivosFormatados {
  url: string
  /** Ausente em formatação concluída antes de o PDF existir. */
  url_pdf?: string
  expira_em: string
}

export type Etapa = 'analisando' | 'formatando'

const INTERVALO_MS = 1000
/** Cinco minutos de consulta; depois disso o usuário decide se tenta de novo. */
const TENTATIVAS = 300

export function listarPerfis(): Promise<PerfilDeFormatacao[]> {
  return buscarNaApi<PerfilDeFormatacao[]>('/rulesets')
}

export function obterFormatado(documentoId: string, perfilId: string): Promise<ArquivosFormatados> {
  return buscarNaApi<ArquivosFormatados>(
    `/documentos/${documentoId}/formatado?ruleset_id=${encodeURIComponent(perfilId)}`,
  )
}

async function aguardar(job: Job, tentativas = TENTATIVAS): Promise<void> {
  if (job.status === 'concluido') {
    return
  }
  if (job.status === 'falhou' || job.status === 'cancelado') {
    throw new Error('o processamento falhou; tente de novo')
  }
  if (tentativas === 0) {
    throw new Error('o processamento está demorando; tente de novo em instantes')
  }
  await new Promise((resolver) => {
    setTimeout(resolver, INTERVALO_MS)
  })
  return aguardar(await buscarNaApi<Job>(`/jobs/${job.id}`), tentativas - 1)
}

/** Analisa (se preciso) e formata o documento, esperando cada job terminar. */
export async function formatarDocumento(
  documentoId: string,
  perfilId: string,
  aoMudarDeEtapa: (etapa: Etapa) => void,
): Promise<void> {
  // Reanalisar um documento já analisado sobrescreveria a estrutura confirmada.
  const { status } = await obterDocumento(documentoId)
  if (status !== 'analisado' && status !== 'formatado') {
    aoMudarDeEtapa('analisando')
    // Em "falhou" com estrutura isto reanalisa, o que também é uma nova tentativa válida.
    await aguardar(
      await buscarNaApi<Job>(`/documentos/${documentoId}/analisar`, { method: 'POST' }),
    )
  }

  aoMudarDeEtapa('formatando')
  let job = await buscarNaApi<Job>(`/documentos/${documentoId}/formatar`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ ruleset_id: perfilId }),
  })
  // O POST é idempotente e devolve o job que falhou; reenfileirar é a nova tentativa.
  if (job.status === 'falhou') {
    job = await buscarNaApi<Job>(`/jobs/${job.id}/reenfileirar`, { method: 'POST' })
  }
  await aguardar(job)
}
