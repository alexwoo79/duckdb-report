const SHARE_REQUEST_TIMEOUT_MS = 10_000;

export const SHARE_OFFLINE_MESSAGE =
  "分享主机可能已休眠或离开局域网，正在等待恢复。";

export class SessionError extends Error {}

export class PasswordError extends SessionError {
  constructor(
    message: string,
    readonly code: string,
  ) {
    super(message);
    this.name = "PasswordError";
  }
}

export class ConnectionError extends Error {
  constructor(message = SHARE_OFFLINE_MESSAGE) {
    super(message);
    this.name = "ConnectionError";
  }
}

export function isConnectionError(error: unknown): error is ConnectionError {
  return error instanceof ConnectionError;
}

export async function shareFetch(
  input: RequestInfo | URL,
  init?: RequestInit,
  timeoutMs = SHARE_REQUEST_TIMEOUT_MS,
): Promise<Response> {
  const controller = new AbortController();
  let timedOut = false;
  const timer = window.setTimeout(() => {
    timedOut = true;
    controller.abort();
  }, timeoutMs);
  try {
    return await fetch(input, {
      ...init,
      signal: controller.signal,
    });
  } catch (caught) {
    if (
      timedOut ||
      caught instanceof TypeError ||
      (caught instanceof DOMException && caught.name === "AbortError")
    ) {
      throw new ConnectionError();
    }
    throw caught;
  } finally {
    window.clearTimeout(timer);
  }
}

export async function requestShareJSON<T>(
  url: string,
  init?: RequestInit,
): Promise<T> {
  const response = await shareFetch(url, {
    credentials: "same-origin",
    ...init,
    headers: {
      ...(init?.body ? { "Content-Type": "application/json" } : {}),
      ...(init?.headers ?? {}),
    },
  });
  if (response.status === 401 || response.status === 409) {
    let message =
      response.status === 401
        ? "分享会话已失效，请重新打开完整分享链接。"
        : "分享设置已更新，请重试。";
    let code = "";
    try {
      const body = (await response.json()) as { error?: string; code?: string };
      if (body.error) message = body.error;
      if (body.code) code = body.code;
    } catch {
      // Keep the default message when the response is not JSON.
    }
    if (code === "password_required" || code === "invalid_password") {
      throw new PasswordError(message, code);
    }
    if (response.status === 409) throw new Error(message);
    throw new SessionError(message);
  }
  if (!response.ok) {
    let message = `请求失败（${response.status}）`;
    try {
      const body = (await response.json()) as { error?: string };
      if (body.error) message = body.error;
    } catch {
      // Keep the generic HTTP message.
    }
    throw new Error(message);
  }
  return (await response.json()) as T;
}
