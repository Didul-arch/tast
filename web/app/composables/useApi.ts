// Thin wrapper over $fetch for the Go API: unwraps the {code,status,message,errors,data,meta}
// envelope and sends signed-out users to the sign-in page.
export class ApiError extends Error {
  constructor(public code: number, message: string, public details?: unknown) { super(message) }
}

type Opts = { method?: 'GET' | 'POST' | 'PATCH' | 'PUT' | 'DELETE'; body?: unknown; query?: Record<string, unknown> }

export async function api<T>(path: string, opts: Opts = {}): Promise<T> {
  const res = await apiRaw<T>(path, opts)
  return res.data as T
}

export async function apiRaw<T>(path: string, opts: Opts = {}): Promise<{ data: T; meta?: unknown }> {
  try {
    return await $fetch<{ data: T; meta?: unknown }>(path, {
      method: opts.method ?? 'GET',
      body: opts.body as BodyInit | Record<string, unknown> | undefined,
      query: opts.query,
      credentials: 'same-origin',
    })
  } catch (e: unknown) {
    const err = e as { status?: number; data?: { message?: string; errors?: unknown } }
    const code = err.status ?? 0
    if (code === 401 && !path.startsWith('/api/me')) {
      const route = useRoute()
      await navigateTo({ path: '/signin', query: { next: route.fullPath } })
    }
    const detail = typeof err.data?.errors === 'string' ? err.data.errors.replace(/^invalid input: /, '') : undefined
    throw new ApiError(code, detail ?? err.data?.message ?? 'Something went wrong', err.data?.errors)
  }
}

/** Uploads one file into a project (multipart "file"); the server checks its type and size. */
export async function uploadFile(projectId: string, file: File) {
  const form = new FormData()
  form.append('file', file, file.name)
  return api<import('~/utils/types').FileDoc>(`/api/projects/${projectId}/files`, { method: 'POST', body: form })
}
