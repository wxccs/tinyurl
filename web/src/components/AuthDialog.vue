<script setup>
import { reactive, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuth } from '../composables/useAuth'

const visible = defineModel({ type: Boolean, default: false })
const props = defineProps({
  initialMode: { type: String, default: 'login' },
  allowRegistration: { type: Boolean, default: true },
  requireEmailVerification: { type: Boolean, default: false },
  emailEnabled: { type: Boolean, default: false },
  keycloakEnabled: { type: Boolean, default: false },
})
const emit = defineEmits(['authenticated', 'forgot-password', 'resend-verification'])

const { t, locale } = useI18n()
const { login, register } = useAuth()

const activeTab = shallowRef('login')
const submitting = shallowRef(false)
const loginForm = reactive({ username: '', password: '' })
const registerForm = reactive({ username: '', password: '', confirmPassword: '', email: '' })

function resolveMode(mode) {
  if (mode === 'register' && props.allowRegistration) {
    return 'register'
  }
  return 'login'
}

function resetForms() {
  loginForm.username = ''
  loginForm.password = ''
  registerForm.username = ''
  registerForm.password = ''
  registerForm.confirmPassword = ''
  registerForm.email = ''
}

watch(visible, (open) => {
  if (!open) {
    return
  }
  activeTab.value = resolveMode(props.initialMode)
  resetForms()
})

watch(() => props.initialMode, (mode) => {
  if (!visible.value) {
    return
  }
  activeTab.value = resolveMode(mode)
})

async function submitLogin() {
  if (!loginForm.username.trim() || !loginForm.password) {
    ElMessage.warning(t('auth.usernameRequired'))
    return
  }
  submitting.value = true
  try {
    const result = await login(loginForm.username.trim(), loginForm.password)
    if (!result.ok) {
      ElMessage.error(result.msg)
      return
    }
    ElMessage.success(t('auth.loginSuccess'))
    visible.value = false
    emit('authenticated', result.user)
  } finally {
    submitting.value = false
  }
}

async function submitRegister() {
  if (!registerForm.username.trim() || !registerForm.password) {
    ElMessage.warning(t('auth.usernameRequired'))
    return
  }
  if (props.requireEmailVerification && !registerForm.email.trim()) {
    ElMessage.warning(t('auth.emailRequired'))
    return
  }
  if (registerForm.password !== registerForm.confirmPassword) {
    ElMessage.warning(t('auth.passwordMismatch'))
    return
  }
  submitting.value = true
  try {
    const result = await register(registerForm.username.trim(), registerForm.password, {
      email: registerForm.email.trim(),
      language: locale.value,
    })
    if (!result.ok) {
      ElMessage.error(result.msg)
      return
    }
    if (result.requiresVerification) {
      ElMessage.success(t('auth.registerVerifyEmail'))
      visible.value = false
      return
    }
    ElMessage.success(t('auth.registerSuccess'))
    visible.value = false
    emit('authenticated', result.user)
  } finally {
    submitting.value = false
  }
}

function openForgotPassword() {
  visible.value = false
  emit('forgot-password')
}

function openResendVerification() {
  visible.value = false
  emit('resend-verification')
}

function loginWithKeycloak() {
  window.location.href = '/api/auth/keycloak/login'
}
</script>

<template>
  <el-dialog
    v-model="visible"
    :title="activeTab === 'register' ? $t('auth.registerTitle') : $t('auth.loginTitle')"
    width="min(420px, 92vw)"
    destroy-on-close
  >
    <el-tabs v-model="activeTab">
      <el-tab-pane :label="$t('auth.loginTitle')" name="login">
        <el-form label-position="top" @submit.prevent="submitLogin">
          <el-form-item :label="$t('auth.username')">
            <el-input
              v-model="loginForm.username"
              :placeholder="$t('auth.usernamePlaceholder')"
              autocomplete="username"
            />
          </el-form-item>
          <el-form-item :label="$t('auth.password')">
            <el-input
              v-model="loginForm.password"
              type="password"
              show-password
              :placeholder="$t('auth.passwordPlaceholder')"
              autocomplete="current-password"
              @keyup.enter="submitLogin"
            />
          </el-form-item>
          <el-button
            type="primary"
            class="submit-button"
            :loading="submitting"
            @click="submitLogin"
          >
            {{ $t('auth.loginButton') }}
          </el-button>
          <div v-if="emailEnabled" class="forgot-link">
            <el-button link type="primary" @click="openResendVerification">
              {{ $t('auth.resendVerification') }}
            </el-button>
            <el-button link type="primary" @click="openForgotPassword">
              {{ $t('auth.forgotPassword') }}
            </el-button>
          </div>
        </el-form>
      </el-tab-pane>

      <el-tab-pane
        v-if="allowRegistration"
        :label="$t('auth.registerTitle')"
        name="register"
      >
        <el-form label-position="top" @submit.prevent="submitRegister">
          <el-form-item :label="$t('auth.username')">
            <el-input
              v-model="registerForm.username"
              :placeholder="$t('auth.usernamePlaceholder')"
              autocomplete="username"
            />
          </el-form-item>
          <el-form-item v-if="emailEnabled || requireEmailVerification" :label="$t('auth.email')">
            <el-input
              v-model="registerForm.email"
              type="email"
              :placeholder="$t('auth.emailPlaceholder')"
              autocomplete="email"
            />
          </el-form-item>
          <el-form-item :label="$t('auth.password')">
            <el-input
              v-model="registerForm.password"
              type="password"
              show-password
              :placeholder="$t('auth.passwordPlaceholder')"
              autocomplete="new-password"
            />
          </el-form-item>
          <el-form-item :label="$t('auth.confirmPassword')">
            <el-input
              v-model="registerForm.confirmPassword"
              type="password"
              show-password
              :placeholder="$t('auth.confirmPasswordPlaceholder')"
              autocomplete="new-password"
              @keyup.enter="submitRegister"
            />
          </el-form-item>
          <el-button
            type="primary"
            class="submit-button"
            :loading="submitting"
            @click="submitRegister"
          >
            {{ $t('auth.registerButton') }}
          </el-button>
        </el-form>
      </el-tab-pane>
    </el-tabs>

    <template v-if="keycloakEnabled" #footer>
      <div class="keycloak-footer">
        <el-divider>{{ $t('auth.or') }}</el-divider>
        <el-button class="keycloak-button" @click="loginWithKeycloak">
          {{ $t('auth.keycloakLogin') }}
        </el-button>
      </div>
    </template>
  </el-dialog>
</template>

<style scoped>
.submit-button {
  width: 100%;
}

.forgot-link {
  margin-top: 8px;
  text-align: right;
}

.keycloak-footer {
  width: 100%;
}

.keycloak-button {
  width: 100%;
}
</style>
