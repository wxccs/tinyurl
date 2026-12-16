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

async function register(username, password, options = {}) {
  try {
    const body = { username, password }
    if (options.email) {
      body.email = options.email
    }
    if (options.language) {
      body.language = options.language
    }
    const { ok, data } = await apiRequest('/api/auth/register', {
      method: 'POST',
      body,
    })
    if (!ok || data?.code !== 0) {
      return { ok: false, msg: data?.msg || 'Registration failed' }
    }
    await fetchMe()
    if (!state.user) {
      return { ok: true, user: data.data, requiresVerification: true }
    }
    return { ok: true, user: state.user }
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

async function verifyEmail(token) {
  try {
    const { ok, data } = await apiRequest('/api/auth/email/verify', {
      method: 'POST',
      body: { token },
    })
    if (!ok || data?.code !== 0) {
      return { ok: false, msg: data?.msg || 'Email verification failed' }
    }
    await fetchMe()
    return { ok: true, user: data.data }
  } catch {
    return { ok: false, msg: 'Email verification failed' }
  }
}

async function resendVerification(email) {
  try {
    const body = email ? { email } : {}
    const { ok, data } = await apiRequest('/api/auth/email/resend', {
      method: 'POST',
      body,
    })
    if (!ok || data?.code !== 0) {
      return { ok: false, msg: data?.msg || 'Failed to resend verification email' }
    }
    return { ok: true, msg: data?.msg }
  } catch {
    return { ok: false, msg: 'Failed to resend verification email' }
  }
}

async function forgotPassword(email) {
  try {
    const { ok, data } = await apiRequest('/api/auth/password/forgot', {
      method: 'POST',
      body: { email },
    })
    if (!ok || data?.code !== 0) {
      return { ok: false, msg: data?.msg || 'Failed to send reset email' }
    }
    return { ok: true, msg: data?.msg }
  } catch {
    return { ok: false, msg: 'Failed to send reset email' }
  }
}

async function resetPassword(token, newPassword) {
  try {
    const { ok, data } = await apiRequest('/api/auth/password/reset', {
      method: 'POST',
      body: { token, new_password: newPassword },
    })
    if (!ok || data?.code !== 0) {
      return { ok: false, msg: data?.msg || 'Failed to reset password' }
    }
    return { ok: true }
  } catch {
    return { ok: false, msg: 'Failed to reset password' }
  }
}

async function changePassword(currentPassword, newPassword) {
  try {
    const { ok, data } = await apiRequest('/api/auth/password/change', {
      method: 'POST',
      body: { current_password: currentPassword, new_password: newPassword },
    })
    if (!ok || data?.code !== 0) {
      return { ok: false, msg: data?.msg || 'Failed to change password' }
    }
    state.user = data.data
    state.loaded = true
    return { ok: true, user: data.data }
  } catch {
    return { ok: false, msg: 'Failed to change password' }
  }
}

async function updatePreferences(language) {
  try {
    const { ok, data } = await apiRequest('/api/auth/preferences', {
      method: 'PUT',
      body: { language },
    })
    if (!ok || data?.code !== 0) {
      return { ok: false, msg: data?.msg || 'Failed to update preferences' }
    }
    state.user = data.data
    state.loaded = true
    return { ok: true, user: data.data }
  } catch {
    return { ok: false, msg: 'Failed to update preferences' }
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
    verifyEmail,
    resendVerification,
    forgotPassword,
    resetPassword,
    changePassword,
    updatePreferences,
  }
}
