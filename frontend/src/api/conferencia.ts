import { buscarNaApi } from './cliente'

export interface Revista {
  slug: string
  nome: string
  fonte: string
}

export interface Achado {
  regra: string
  titulo: string
  situacao: 'cumpre' | 'nao_cumpre' | 'verificar'
  detalhe: string
}

export interface Conferencia {
  revista: Revista
  achados: Achado[]
}

export function listarRevistas(): Promise<Revista[]> {
  return buscarNaApi<Revista[]>('/revistas')
}

export function conferirDocumento(documentoId: string, revista: string): Promise<Conferencia> {
  return buscarNaApi<Conferencia>(
    `/documentos/${documentoId}/conferencia?revista=${encodeURIComponent(revista)}`,
  )
}
