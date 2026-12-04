/**
 * Cloudflare Workers + Static Assets 统一入口
 * 仅供 Cloudflare Workers /「Deploy to Cloudflare」一键部署使用；
 * 原有 Cloudflare Pages 部署仍直接使用 functions/api/[[route]].ts，两者零冲突。
 */
import { onRequest } from '../functions/api/[[route]]';

export interface WorkerEnv {
  DB?: D1Database;
  ASSETS?: Fetcher;
  [key: string]: unknown;
}

export default {
  async fetch(request: Request, env: WorkerEnv, ctx: ExecutionContext): Promise<Response> {
    const url = new URL(request.url);

    if (url.pathname.startsWith('/api/')) {
      return onRequest({
        request,
        env,
        params: {},
        waitUntil: ctx.waitUntil.bind(ctx),
        passThroughOnException: ctx.passThroughOnException.bind(ctx),
        next: async () => new Response('Not Found', { status: 404 }),
        functionPath: url.pathname,
        data: {},
      } as unknown as EventContext<WorkerEnv, string, Record<string, unknown>>);
    }

    if (env.ASSETS) {
      return env.ASSETS.fetch(request);
    }

    return new Response('Not Found', { status: 404 });
  },
};
