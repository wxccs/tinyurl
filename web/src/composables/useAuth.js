import { reactive, readonly } from 'vue'
import { apiRequest } from '../api'

const state = reactive({
  user: null,
  loaded: false,
})

async function fetchMe() {
  try {
    const { ok, data } = await apiRequest('/api/auth/me')
    state.user = ok && data?.code === 0 ? data.data : null
  } catch {
    state.user = null
  } finally {
    state.loaded = true
  }
  return state.user
}

async function login(username, password) {
  try {
    const { ok, data } = await apiRequest('/api/auth/login', {
      method: 'POST',
      body: { username, password },
    })
    if (!ok || data?.code !== 0) {
      return { ok: false, msg: data?.msg || 'Login failed' }
    }
    state.user = data.data
    state.loaded = true
    return { ok: true, user: data.data }
  } catch {
    return { ok: false, msg: 'Login failed' }
  }
}

async function register(username, password) {
  try {
    const { ok, data } = await apiRequest('/api/auth/register', {
      method: 'POST',
      body: { username, password },
    })
    if (!ok || data?.code !== 0) {
      return { ok: false, msg: data?.msg || 'Registration failed' }
    }
    state.user = data.data
    state.loaded = true
    return { ok: true, user: data.data }
  } catch {
    return { ok: false, msg: 'Registration failed' }
  }
}

async function logout() {
  try {
    await apiRequest('/api/auth/logout', { method: 'POST' })
  } finally {
    state.user = null
  }
}

async function unlinkKeycloak() {
  try {
    const { ok, data } = await apiRequest('/api/auth/keycloak/unlink', { method: 'POST' })
    if (!ok || data?.code !== 0) {
      return { ok: false, msg: data?.msg || 'Unlink failed' }
    }
    state.user = data.data
    return { ok: true, user: data.data }
  } catch {
    return { ok: false, msg: 'Unlink failed' }
  }
}

async function bindKeycloak(password) {
  try {
    const { ok, data } = await apiRequest('/api/auth/keycloak/bind', {
      method: 'POST',
      body: { password },
    })
    if (!ok || data?.code !== 0) {
      return { ok: false, msg: data?.msg || 'Bind failed' }
    }
    state.user = data.data
    state.loaded = true
    return { ok: true, user: data.data }
  } catch {
    return { ok: false, msg: 'Bind failed' }
  }
}

export function useAuth() {
  return {
    state: readonly(state),
    fetchMe,
    login,
    register,
    logout,
    unlinkKeycloak,
    bindKeycloak,
  }
}
