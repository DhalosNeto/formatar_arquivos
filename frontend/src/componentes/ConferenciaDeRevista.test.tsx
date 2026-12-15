import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { ConferenciaDeRevista } from './ConferenciaDeRevista'

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('ConferenciaDeRevista', () => {
  it('mostra primeiro o que não cumpre, com a situação escrita', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (entrada: string) => ({
        ok: true,
        status: 200,
        json: async () =>
          entrada.startsWith('/v1/revistas')
            ? [{ slug: 'mercator', nome: 'Mercator (UFC)' }]
            : {
                achados: [
                  { regra: 'a', titulo: 'Resumos', situacao: 'cumpre', detalhe: '' },
                  { regra: 'b', titulo: 'Tamanho', situacao: 'nao_cumpre', detalhe: '51611' },
                ],
              },
      })),
    )
    render(
      <QueryClientProvider client={new QueryClient()}>
        <ConferenciaDeRevista documentoId="doc-1" />
      </QueryClientProvider>,
    )

    fireEvent.click(await screen.findByRole('button', { name: 'Conferir' }))

    const itens = await screen.findAllByRole('listitem')
    expect(itens[0]).toHaveTextContent('Não cumpre: Tamanho')
    expect(itens[1]).toHaveTextContent('Cumpre: Resumos')
  })
})
