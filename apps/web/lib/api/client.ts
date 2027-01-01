import type { ZodType } from 'zod'

export const API_BASE = '/api/v1'
export const CSRF_COOKIE = 'ds_csrf'
export const CSRF_HEADER = 'X-CSRF-Token'
export const IDEMPOTENCY_HEADER = 'Idempotency-Key'
/** Lets the API give new accounts the browser's time zone. */
export const TIMEZONE_HEADER = 'X-Timezone'

export function browserTimeZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone || ''
}

const UNSAFE_METHODS = new Set(['POST', 'PUT', 'PATCH', 'DELETE'])

export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
export type ApiErrorDetails = Record<string, string>

/** Error raised for every non-2xx response, network failure or unexpected response shape. */
export class ApiError extends Error {
  readonly code: string
  readonly status: number
  readonly details: ApiErrorDetails
  /** Values for the translated sentence of `code`. */
  readonly params: Record<string, unknown>
  readonly requestId: string | null
  readonly retryAfter: number | null

  constructor(init: {
    code: string
    status: number
    message: string
    details?: ApiErrorDetails
    params?: Record<string, unknown>
    requestId?: string | null
    retryAfter?: number | null
  }) {
    super(init.message)
    this.name = 'ApiError'
    this.code = init.code
    this.status = init.status
    this.details = init.details ?? {}
    this.params = init.params ?? {}
    this.requestId = init.requestId ?? null
    this.retryAfter = init.retryAfter ?? null
  }

  /** True when the caller has no usable session (redirect to sign-in). */
  get isAuthError(): boolean {
    return this.status === 401
  }

  get isValidationError(): boolean {
    return this.status === 422 && this.code === 'validation_failed'
  }
}

export function isApiError(error: unknown): error is ApiError {
  return error instanceof ApiError
}

/** Reads one cookie value. `source` defaults to document.cookie (empty on the server). */
export function readCookie(name: string, source?: string): string | null {
  const cookieString = source ?? (typeof document === 'undefined' ? '' : document.cookie)
  if (!cookieString) return null
  for (const part of cookieString.split(';')) {
    const separator = part.indexOf('=')
    if (separator < 0) continue
    if (part.slice(0, separator).trim() !== name) continue
    const raw = part.slice(separator + 1).trim()
    try {
      return decodeURIComponent(raw)
    } catch {
      return raw
    }
  }
  return null
}

export type QueryParams = Record<string, string | number | boolean | null | undefined>

export function buildUrl(path: string, query?: QueryParams): string {
  const normalized = path.startsWith('/') ? path : `/${path}`
  const url = `${API_BASE}${normalized}`
  if (!query) return url
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined || value === null || value === '') continue
    params.set(key, String(value))
  }
  const search = params.toString()
  return search ? `${url}?${search}` : url
}

export interface RequestOptions {
  method?: HttpMethod
  query?: QueryParams
  body?: unknown
  idempotencyKey?: string
  signal?: AbortSignal
}

interface RawResponse {
  status: number
  json: unknown
  headers: Headers
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function parseRetryAfter(headers: Headers): number | null {
  const value = headers.get('Retry-After')
  if (!value) return null
  const seconds = Number(value)
  if (Number.isFinite(seconds)) return Math.max(0, Math.round(seconds))
  const date = Date.parse(value)
  if (Number.isNaN(date)) return null
  return Math.max(0, Math.round((date - Date.now()) / 1000))
}

function toStringRecord(value: unknown): ApiErrorDetails {
  if (!isRecord(value)) return {}
  const result: ApiErrorDetails = {}
  for (const [key, detail] of Object.entries(value)) {
    if (typeof detail === 'string') result[key] = detail
  }
  return result
}

/** Converts an error response (any status) into an ApiError, tolerating non-JSON bodies. */
export function errorFromResponse(status: number, json: unknown, headers: Headers): ApiError {
  const requestId =
    (isRecord(json) && typeof json.request_id === 'string' ? json.request_id : null) ??
    headers.get('X-Request-ID')
  const retryAfter = parseRetryAfter(headers)
  if (isRecord(json) && isRecord(json.error) && typeof json.error.code === 'string') {
    return new ApiError({
      code: json.error.code,
      status,
      message: typeof json.error.message === 'string' ? json.error.message : json.error.code,
      details: toStringRecord(json.error.details),
      params: isRecord(json.error.params) ? json.error.params : {},
      requestId,
      retryAfter,
    })
  }
  return new ApiError({ code: `http_${status}`, status, message: `HTTP ${status}`, requestId, retryAfter })
}

/** Sends one request. The browser's is fetch; the server replaces it (lib/api/server.ts). */
export type Transport = (url: string, init: RequestInit) => Promise<Response>

let transport: Transport = (url, init) => fetch(url, init)

export function setTransport(next: Transport): void {
  transport = next
}

/** Reads a public document of the API outside /api/v1 (/.well-known); null when it is not there. */
export async function readDocument(url: string): Promise<unknown> {
  const response = await transport(url, { headers: { accept: 'application/json' } })
  return response.ok ? response.json().catch(() => null) : null
}

async function send(path: string, options: RequestOptions): Promise<RawResponse> {
  const method = options.method ?? 'GET'
  const headers = new Headers({ Accept: 'application/json' })
  const timeZone = browserTimeZone()
  if (timeZone) headers.set(TIMEZONE_HEADER, timeZone)
  if (UNSAFE_METHODS.has(method)) {
    const csrf = readCookie(CSRF_COOKIE)
    if (csrf) headers.set(CSRF_HEADER, csrf)
    if (options.idempotencyKey) headers.set(IDEMPOTENCY_HEADER, options.idempotencyKey)
  }
  let body: string | undefined
  if (options.body !== undefined) {
    headers.set('Content-Type', 'application/json')
    body = JSON.stringify(options.body)
  }

  let response: Response
  try {
    response = await transport(buildUrl(path, options.query), {
      method,
      headers,
      body,
      credentials: 'same-origin',
      cache: 'no-store',
      signal: options.signal,
    })
  } catch (cause) {
    if (cause instanceof DOMException && cause.name === 'AbortError') throw cause
    throw new ApiError({ code: 'network_error', status: 0, message: 'Network request failed' })
  }

  let json: unknown = undefined
  if (response.status !== 204) {
    const text = await response.text()
    if (text) {
      try {
        json = JSON.parse(text)
      } catch {
        json = undefined
      }
    }
  }

  if (!response.ok) throw errorFromResponse(response.status, json, response.headers)
  return { status: response.status, json, headers: response.headers }
}

function invalidResponse(status: number, headers: Headers, detail: string): ApiError {
  return new ApiError({
    code: 'invalid_response',
    status,
    message: `Unexpected response from server: ${detail}`,
    requestId: headers.get('X-Request-ID'),
  })
}

function validate<T>(schema: ZodType<T>, value: unknown, raw: RawResponse): T {
  const parsed = schema.safeParse(value)
  if (!parsed.success) {
    const issue = parsed.error.issues[0]
    const where = issue ? `${issue.path.join('.') || '(root)'}: ${issue.message}` : 'invalid'
    throw invalidResponse(raw.status, raw.headers, where)
  }
  return parsed.data
}

/** Performs a request that returns `{data: T}` and validates `data` against `schema`. */
export async function apiData<T>(path: string, schema: ZodType<T>, options: RequestOptions = {}): Promise<T> {
  const raw = await send(path, options)
  if (!isRecord(raw.json) || !('data' in raw.json)) throw invalidResponse(raw.status, raw.headers, 'missing data envelope')
  return validate(schema, raw.json.data, raw)
}

/** For an endpoint that answers 204 when it has nothing to say and `{data}` when it does. */
export async function apiDataOrNothing<T>(path: string, schema: ZodType<T>, options: RequestOptions = {}): Promise<T | null> {
  const raw = await send(path, options)
  if (raw.status === 204) return null
  if (!isRecord(raw.json) || !('data' in raw.json)) throw invalidResponse(raw.status, raw.headers, 'missing data envelope')
  return validate(schema, raw.json.data, raw)
}

/** Performs a request whose successful response has no body we need (204, 202). */
export async function apiVoid(path: string, options: RequestOptions = {}): Promise<void> {
  await send(path, options)
}

export interface CursorPage<T> {
  data: T[]
  nextCursor: string | null
}

/** Performs a cursor-paginated request returning `{data: T[], next_cursor}`. */
export async function apiPage<T>(path: string, schema: ZodType<T[]>, options: RequestOptions = {}): Promise<CursorPage<T>> {
  const raw = await send(path, options)
  if (!isRecord(raw.json) || !('data' in raw.json)) throw invalidResponse(raw.status, raw.headers, 'missing data envelope')
  const data = validate(schema, raw.json.data ?? [], raw)
  const cursor = raw.json.next_cursor
  return { data, nextCursor: typeof cursor === 'string' && cursor !== '' ? cursor : null }
}

/** Performs a request and validates the whole JSON body (for envelopes with sibling fields, e.g. unread_count). */
export async function apiEnvelope<T>(path: string, schema: ZodType<T>, options: RequestOptions = {}): Promise<T> {
  const raw = await send(path, options)
  if (!isRecord(raw.json)) throw invalidResponse(raw.status, raw.headers, 'missing body')
  return validate(schema, raw.json, raw)
}

export function newIdempotencyKey(): string {
  return globalThis.crypto.randomUUID()
}
