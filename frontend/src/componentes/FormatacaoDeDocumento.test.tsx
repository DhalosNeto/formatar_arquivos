import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { FormatacaoDeDocumento } from './FormatacaoDeDocumento'

/** API falsa: devolve o corpo por "MÉTODO caminho" e registra o que foi chamado. */
function mockarApi(rotas: Record<string, unknown>) {
  const chamadas: string[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (entrada: string, opcoes?: RequestInit) => {
      const chave = `${opcoes?.method ?? 'GET'} ${entrada.split('?')[0]}`
      chamadas.push(chave)
      if (!(chave in rotas)) {
        throw new Error(`rota não mockada: ${chave}`)
      }
      return { ok: true, status: 200, json: async () => rotas[chave] }
    }),
  )
  return chamadas
}

function formatar() {
  const cliente = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={cliente}>
      <FormatacaoDeDocumento documentoId="doc-1" />
    </QueryClientProvider>,
  )
  return screen.findByRole('button', { name: 'Formatar' }).then((botao) => fireEvent.click(botao))
}

const perfis = { 'GET /v1/rulesets': [{ id: 'perfil-1', nome: 'ABNT', versao: 2 }] }
const arquivos = {
  'GET /v1/documentos/doc-1/formatado': {
    url: 'http://storage/a.docx',
    url_pdf: 'http://storage/a.pdf',
  },
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('FormatacaoDeDocumento', () => {
  it('analisa, formata e oferece DOCX e PDF', async () => {
    const chamadas = mockarApi({
      ...perfis,
      ...arquivos,
      'GET /v1/documentos/doc-1': { status: 'recebido' },
      'POST /v1/documentos/doc-1/analisar': { id: 'j1', status: 'concluido' },
      'POST /v1/documentos/doc-1/formatar': { id: 'j2', status: 'concluido' },
    })

    await formatar()

    expect(await screen.findByRole('link', { name: 'Baixar DOCX' })).toHaveAttribute(
      'href',
      'http://storage/a.docx',
    )
    expect(screen.getByRole('link', { name: 'Abrir PDF' })).toHaveAttribute(
      'href',
      'http://storage/a.pdf',
    )
    expect(chamadas).toContain('POST /v1/documentos/doc-1/analisar')
    // O foco segue para o download em vez de voltar ao começo da página.
    expect(screen.getByRole('link', { name: 'Baixar DOCX' })).toHaveFocus()
  })

  it('não reanalisa documento analisado e reenfileira o job que falhou', async () => {
    const chamadas = mockarApi({
      ...perfis,
      ...arquivos,
      'GET /v1/documentos/doc-1': { status: 'analisado' },
      'POST /v1/documentos/doc-1/formatar': { id: 'j2', status: 'falhou' },
      'POST /v1/jobs/j2/reenfileirar': { id: 'j2', status: 'concluido' },
    })

    await formatar()

    await screen.findByRole('link', { name: 'Baixar DOCX' })
    expect(chamadas).toContain('POST /v1/jobs/j2/reenfileirar')
    expect(chamadas).not.toContain('POST /v1/documentos/doc-1/analisar')
  })
})

describe('FormatacaoDeDocumento com falha', () => {
  it('avisa que o arquivo continua salvo e oferece tentar de novo', async () => {
    mockarApi({
      ...perfis,
      'GET /v1/documentos/doc-1': { status: 'analisado' },
      'POST /v1/documentos/doc-1/formatar': { id: 'j2', status: 'pendente' },
      'GET /v1/jobs/j2': { id: 'j2', status: 'falhou' },
    })

    await formatar()

    expect(await screen.findByRole('alert', {}, { timeout: 3000 })).toHaveTextContent(/continua salvo/)
    expect(screen.getByRole('button', { name: 'Tentar de novo' })).toBeEnabled()
  })
})
