import { useAuthStore } from "@/stores/auth";
import { renew, logout, parseToken, replacementToken } from "@/utils/auth";
import { baseURL } from "@/utils/constants";
import { encodePath } from "@/utils/url";

export class StatusError extends Error {
  constructor(
    message: any,
    public status?: number,
    public is_canceled?: boolean
  ) {
    super(message);
    this.name = "StatusError";
  }
}

export async function fetchURL(
  url: string,
  opts: ApiOpts,
  auth = true
): Promise<Response> {
  const authStore = useAuthStore();

  opts = opts || {};
  opts.headers = opts.headers || {};

  const { headers, ...rest } = opts;
  const send = async (token: string) => {
    try {
      return await fetch(`${baseURL}${url}`, {
        headers: {
          "X-Auth": token,
          ...headers,
        },
        ...rest,
      });
    } catch (e) {
      // Check if the error is an intentional cancellation
      if (e instanceof Error && e.name === "AbortError") {
        throw new StatusError("000 No connection", 0, true);
      }
      throw new StatusError("000 No connection", 0);
    }
  };

  let token = authStore.jwt;
  let res = await send(token);

  // The token may have been renewed while the request was on its way. It was
  // rejected before being handled, so it is safe to send it again.
  if (auth && res.status === 401) {
    const replacement = await replacementToken(token);
    if (replacement) {
      parseToken(replacement);
      token = replacement;
      res = await send(token);
    }
  }

  // Skip the renewal if the token this response refers to is already replaced.
  if (
    auth &&
    res.headers.get("X-Renew-Token") === "true" &&
    token === authStore.jwt
  ) {
    await renew(token);
  }

  if (res.status < 200 || res.status > 299) {
    const body = await res.text();
    const error = new StatusError(
      body || `${res.status} ${res.statusText}`,
      res.status
    );

    if (auth && res.status == 401) {
      logout();
    }

    throw error;
  }

  return res;
}

export async function fetchJSON<T>(url: string, opts?: any): Promise<T> {
  const res = await fetchURL(url, opts);

  if (res.status === 200) {
    return res.json() as Promise<T>;
  }

  throw new StatusError(`${res.status} ${res.statusText}`, res.status);
}

export function removePrefix(url: string): string {
  url = url.split("/").splice(2).join("/");

  if (url === "") url = "/";
  if (url[0] !== "/") url = "/" + url;
  return url;
}

export function createURL(endpoint: string, searchParams = {}): string {
  let prefix = baseURL;
  if (!prefix.endsWith("/")) {
    prefix = prefix + "/";
  }
  const url = new URL(prefix + encodePath(endpoint), origin);
  url.search = new URLSearchParams(searchParams).toString();

  return url.toString();
}

export function setSafeTimeout(callback: () => void, delay: number): number {
  const MAX_DELAY = 86_400_000;
  let remaining = delay;

  function scheduleNext(): number {
    if (remaining <= MAX_DELAY) {
      return window.setTimeout(callback, remaining);
    } else {
      return window.setTimeout(() => {
        remaining -= MAX_DELAY;
        scheduleNext();
      }, MAX_DELAY);
    }
  }

  return scheduleNext();
}
