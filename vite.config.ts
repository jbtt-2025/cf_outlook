import { defineConfig, Plugin } from 'vite';
import vue from '@vitejs/plugin-vue';
import path from 'path';
import fs from 'fs';

async function pipeWebResponseToNode(response: Response, res: any) {
  res.statusCode = response.status;
  response.headers.forEach((val, key) => {
    res.setHeader(key, val);
  });

  const contentType = response.headers.get('content-type') || '';
  if (contentType.includes('text/event-stream') && response.body) {
    res.setHeader('Cache-Control', 'no-cache, no-transform');
    res.setHeader('Connection', 'keep-alive');
    if (typeof res.flushHeaders === 'function') {
      res.flushHeaders();
    }
    const reader = response.body.getReader();
    try {
      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        if (value) {
          res.write(Buffer.from(value));
        }
      }
    } finally {
      reader.releaseLock();
      res.end();
    }
    return;
  }

  const arrayBuf = await response.arrayBuffer();
  res.end(Buffer.from(arrayBuf));
}

function cloudflarePagesApiPlugin(): Plugin {
  const dbPath = path.resolve(__dirname, '.wrangler/local-dev.sqlite');
  let localDb: any = null;

  return {
    name: 'vite-plugin-cloudflare-pages-api',
    apply: 'serve', // 仅在本地开发调试阶段生效，前端生产构建 (build) 绝不加载，完全解耦 node:sqlite
    async configureServer(server) {
      let DatabaseSync: any = null;
      try {
        const sqliteModule: any = await import('node:sqlite');
        DatabaseSync = sqliteModule.DatabaseSync;
      } catch {
        // Node < 22 或非内建环境
      }

      if (DatabaseSync && !localDb) {
        const dir = path.dirname(dbPath);
        if (!fs.existsSync(dir)) {
          fs.mkdirSync(dir, { recursive: true });
        }
        const db = new DatabaseSync(dbPath);
        db.exec('PRAGMA journal_mode = WAL;');

        localDb = {
          prepare(query: string) {
            let boundValues: any[] = [];
            const trimmedUpper = query.trim().toUpperCase();
            const isReadQuery = trimmedUpper.startsWith('SELECT') || trimmedUpper.startsWith('PRAGMA');
            const stmt = {
              _isReadQuery: isReadQuery,
              bind(...values: any[]) {
                boundValues = values;
                return stmt;
              },
              async first(colName?: string) {
                const prepared = db.prepare(query);
                const row: any = prepared.get(...boundValues);
                if (!row) return null;
                if (colName) return row[colName] ?? null;
                return row;
              },
              async all() {
                const prepared = db.prepare(query);
                const results = prepared.all(...boundValues);
                return { results, success: true, meta: { changes: 0 } };
              },
              async run() {
                const prepared = db.prepare(query);
                const info = prepared.run(...boundValues);
                return {
                  success: true,
                  results: [],
                  meta: {
                    changes: Number(info.changes || 0),
                    last_row_id: Number(info.lastInsertRowid || 0),
                  },
                };
              },
            };
            return stmt;
          },
          async batch(statements: any[]) {
            const results = [];
            for (const s of statements) {
              if (s._isReadQuery) {
                results.push(await s.all());
              } else {
                results.push(await s.run());
              }
            }
            return results;
          },
          async exec(query: string) {
            db.exec(query);
            return { count: 1, duration: 0 };
          },
        };
      }

      server.middlewares.use(async (req, res, next) => {
        if (req.url && req.url.startsWith('/api')) {
          if (!localDb) {
            // 如果未启用 node:sqlite，开发模式下自动转发至 Golang 后端 (127.0.0.1:8080)
            const proxyTarget = 'http://127.0.0.1:8080';
            const targetUrl = `${proxyTarget}${req.url}`;
            try {
              const fetchOptions: any = {
                method: req.method,
                headers: { ...req.headers } as any,
              };
              delete fetchOptions.headers.host;

              if (req.method === 'POST' || req.method === 'PUT' || req.method === 'PATCH' || req.method === 'DELETE') {
                const chunks: any[] = [];
                for await (const chunk of req) {
                  chunks.push(chunk);
                }
                fetchOptions.body = Buffer.concat(chunks);
                fetchOptions.duplex = 'half';
              }

              const backendRes = await fetch(targetUrl, fetchOptions);
              await pipeWebResponseToNode(backendRes, res);
              return;
            } catch (err: any) {
              res.statusCode = 502;
              res.setHeader('Content-Type', 'application/json');
              res.end(JSON.stringify({ success: false, error: 'Golang 后端 (127.0.0.1:8080) 未启动: ' + err.message }));
              return;
            }
          }

          try {
            const protocol = 'http';
            const host = req.headers.host || 'localhost:5173';
            const fullUrl = `${protocol}://${host}${req.url}`;

            let bodyBuffer: Buffer | undefined = undefined;
            if (req.method === 'POST' || req.method === 'PUT' || req.method === 'PATCH' || req.method === 'DELETE') {
              const chunks: any[] = [];
              for await (const chunk of req) {
                chunks.push(chunk);
              }
              bodyBuffer = Buffer.concat(chunks);
            }

            const request = new Request(fullUrl, {
              method: req.method,
              headers: req.headers as any,
              body: bodyBuffer && bodyBuffer.length > 0 ? bodyBuffer : undefined,
              // @ts-ignore
              duplex: 'half',
            });

            const routeModule = await server.ssrLoadModule('/functions/api/[[route]].ts');
            const response: Response = await routeModule.onRequest({
              request,
              env: { DB: localDb },
              params: {},
              waitUntil: () => {},
              next: () => Promise.resolve(new Response()),
              data: {},
            });

            await pipeWebResponseToNode(response, res);
          } catch (error: any) {
            console.error('[API Dev Proxy Error]', error);
            res.statusCode = 500;
            res.setHeader('Content-Type', 'application/json');
            res.end(JSON.stringify({ success: false, error: error?.message || String(error) }));
          }
        } else {
          next();
        }
      });
    },
  };
}

export default defineConfig({
  plugins: [vue(), cloudflarePagesApiPlugin()],
  resolve: {
    preserveSymlinks: true,
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  server: {
    port: 5173,
  },
});
