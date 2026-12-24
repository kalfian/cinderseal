import type { Plugin } from 'vite'
import { createMockApi } from './api.ts'

/** Serves docs/API.md from memory. `--mode mock-setup` starts without users; the setup token is "mock-token". */
export function mockApi(mode: string): Plugin {
  return {
    name: 'cinderseal-mock-api',
    configureServer(server) {
      const handle = createMockApi({ empty: mode === 'mock-setup' })
      server.middlewares.use(async (req, res, next) => {
        if (req.url === '/llms.txt') {
          res.setHeader('content-type', 'text/plain; charset=utf-8')
          res.end('# CinderSeal (mock)\n\nThe Go server sends internal/mcpserver/guide.md here.\n')
          return
        }
        if (!req.url?.startsWith('/api/')) return next()
        const chunks: Buffer[] = []
        for await (const chunk of req) chunks.push(chunk as Buffer)
        const response = await handle(
          new Request(`http://mock${req.url}`, {
            method: req.method,
            headers: req.headers as Record<string, string>,
            body: chunks.length > 0 ? Buffer.concat(chunks) : undefined,
          }),
        )
        res.statusCode = response.status
        response.headers.forEach((value, name) => res.setHeader(name, value))
        res.end(Buffer.from(await response.arrayBuffer()))
      })
    },
  }
}
