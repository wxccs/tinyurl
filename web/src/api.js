export async function apiRequest(path, options = {}) {
  const { method = 'GET', body, headers = {} } = options
  const fetchOptions = {
    method,
    credentials: 'same-origin',
    headers: { ...headers },
  }

  if (body !== undefined) {
    fetchOptions.headers['Content-Type'] = 'application/json'
    fetchOptions.body = JSON.stringify(body)
  }

  const resp = await fetch(path, fetchOptions)
  let data = null
  try {
    data = await resp.json()
  } catch {
    data = null
  }

  return { ok: resp.ok, status: resp.status, data }
}
