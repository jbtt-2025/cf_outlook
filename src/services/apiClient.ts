/**
 * 前端 API 统一请求封装
 * 自动携带 Bearer Token、统一错误处理、401 拦截，以及 POST SSE 流式读取器
 */

const TOKEN_KEY = 'cf_outlook_jwt_token';

export function getStoredToken(): string | null {
  return localStorage.getItem(TOKEN_KEY);
}

export function setStoredToken(token: string | null) {
  if (token) {
    localStorage.setItem(TOKEN_KEY, token);
  } else {
    localStorage.removeItem(TOKEN_KEY);
  }
}

export interface ApiResponse<T = any> {
  success: boolean;
  error?: string;
  message?: string;
  [key: string]: any;
}

export async function apiRequest<T = any>(
  endpoint: string,
  options: RequestInit = {}
): Promise<T> {
  const token = getStoredToken();
  const headers = new Headers(options.headers || {});

  if (!headers.has('Content-Type') && options.body && typeof options.body === 'string') {
    headers.set('Content-Type', 'application/json');
  }

  if (token && !headers.has('Authorization')) {
    headers.set('Authorization', `Bearer ${token}`);
  }

  const response = await fetch(endpoint, {
    ...options,
    headers,
  });

  if (response.status === 401) {
    setStoredToken(null);
    window.dispatchEvent(new CustomEvent('auth:unauthorized'));
  }

  const data: any = await response.json().catch(() => ({}));

  if (!response.ok || (data && data.success === false)) {
    const errorMsg = data?.error || data?.message || `HTTP ${response.status}`;
    const error: any = new Error(errorMsg);
    error.status = response.status;
    error.data = data;
    throw error;
  }

  return data as T;
}

/**
 * POST SSE (text/event-stream) 流式读取器
 * 支持标准 Authorization Header 与 JSON 请求体，逐事件回调解析
 */
export async function apiStreamPost(
  endpoint: string,
  body: any,
  onEvent: (event: string, data: any) => void | Promise<void>,
  signal?: AbortSignal
): Promise<void> {
  const token = getStoredToken();
  const headers = new Headers({
    'Content-Type': 'application/json',
    'Accept': 'text/event-stream',
  });
  if (token) {
    headers.set('Authorization', `Bearer ${token}`);
  }

  const response = await fetch(endpoint, {
    method: 'POST',
    headers,
    body: JSON.stringify(body),
    signal,
  });

  if (response.status === 401) {
    setStoredToken(null);
    window.dispatchEvent(new CustomEvent('auth:unauthorized'));
  }

  if (!response.ok) {
    const data: any = await response.json().catch(() => ({}));
    const err: any = new Error(data?.error || data?.message || `HTTP ${response.status}`);
    err.status = response.status;
    throw err;
  }

  if (!response.body) {
    return;
  }

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';

  const processBlock = async (block: string) => {
    const trimmed = block.trim();
    if (!trimmed) return;
    let eventName = 'message';
    const dataLines: string[] = [];

    for (const line of trimmed.split(/\r?\n/)) {
      if (line.startsWith('event:')) {
        eventName = line.slice(6).trim();
      } else if (line.startsWith('data:')) {
        dataLines.push(line.slice(5).trim());
      }
    }

    if (dataLines.length === 0) return;
    const rawData = dataLines.join('\n');
    let parsed: any = rawData;
    try {
      parsed = JSON.parse(rawData);
    } catch {
      // 保留纯文本
    }
    await onEvent(eventName, parsed);
  };

  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });

      let sepIdx: number;
      while ((sepIdx = buffer.indexOf('\n\n')) !== -1) {
        const block = buffer.slice(0, sepIdx);
        buffer = buffer.slice(sepIdx + 2);
        await processBlock(block);
      }
    }

    if (buffer.trim()) {
      await processBlock(buffer);
    }
  } finally {
    reader.releaseLock();
  }
}

export const api = {
  get: <T = any>(url: string) => apiRequest<T>(url, { method: 'GET' }),
  post: <T = any>(url: string, body?: any, opts?: RequestInit) =>
    apiRequest<T>(url, {
      ...opts,
      method: 'POST',
      body: body !== undefined ? JSON.stringify(body) : undefined,
    }),
  put: <T = any>(url: string, body?: any) =>
    apiRequest<T>(url, {
      method: 'PUT',
      body: body !== undefined ? JSON.stringify(body) : undefined,
    }),
  delete: <T = any>(url: string, body?: any) =>
    apiRequest<T>(url, {
      method: 'DELETE',
      body: body !== undefined ? JSON.stringify(body) : undefined,
    }),
};
