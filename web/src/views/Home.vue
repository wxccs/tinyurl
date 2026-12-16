<script setup>
import { computed, onMounted, reactive, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiRequest } from '../api'
import { useAuth } from '../composables/useAuth'
import { setLocale } from '../i18n'
import AuthDialog from '../components/AuthDialog.vue'
import KeycloakBindDialog from '../components/KeycloakBindDialog.vue'
import MyLinksDialog from '../components/MyLinksDialog.vue'
import UrlForm from '../components/UrlForm.vue'
import AppFooter from '../components/AppFooter.vue'
import LanguageSelector from '../components/LanguageSelector.vue'
import ForgotPasswordDialog from '../components/ForgotPasswordDialog.vue'
import ResetPasswordDialog from '../components/ResetPasswordDialog.vue'
import ChangePasswordDialog from '../components/ChangePasswordDialog.vue'
import ResendVerificationDialog from '../components/ResendVerificationDialog.vue'

const { t, locale } = useI18n()
const { state: authState, fetchMe, logout, unlinkKeycloak, verifyEmail, resendVerification } = useAuth()

const pageTitle = shallowRef(t('app.title'))
const configLoaded = shallowRef(false)
const publicConfig = reactive({
  require_login: false,
  allow_registration: false,
  require_email_verification: false,
  email_enabled: false,
  keycloak_enabled: false,
})
const authDialogVisible = shallowRef(false)
const authDialogMode = shallowRef('login')
const myLinksVisible = shallowRef(false)
const keycloakBindVisible = shallowRef(false)
const keycloakBindUsername = shallowRef('')
const forgotPasswordVisible = shallowRef(false)
const resendVerificationVisible = shallowRef(false)
const resetPasswordVisible = shallowRef(false)
const resetToken = shallowRef('')
const changePasswordVisible = shallowRef(false)

const isLoggedIn = computed(() => !!authState.user)
const canRegister = computed(() => configLoaded.value && publicConfig.allow_registration)

watch(() => authState.user?.language, async (language) => {
  if (language && language !== locale.value) {
    try {
      await setLocale(language)
    } catch {
      // ignore locale switch failure
    }
  }
})

onMounted(async () => {
  try {
    const { ok, data } = await apiRequest('/api/config')
    if (ok && data?.code === 0 && data.data) {
      if (data.data.title) {
        pageTitle.value = data.data.title
        document.title = data.data.title
      }
      publicConfig.require_login = !!data.data.require_login
      publicConfig.allow_registration = data.data.allow_registration === true
      publicConfig.require_email_verification = !!data.data.require_email_verification
      publicConfig.email_enabled = !!data.data.email_enabled
      publicConfig.keycloak_enabled = !!data.data.keycloak_enabled
    }
  } catch {
    // ignore config load failure, fall back to defaults
  } finally {
    configLoaded.value = true
  }
  await fetchMe()
  if (authState.user?.language && authState.user.language !== locale.value) {
    try {
      await setLocale(authState.user.language)
    } catch {
      // ignore locale switch failure
    }
  }
  await handleEmailVerificationQuery()
  handlePasswordResetQuery()
  await checkKeycloakBindPending()
})

function removeQueryParam(key) {
  const url = new URL(window.location.href)
  url.searchParams.delete(key)
  const query = url.searchParams.toString()
  window.history.replaceState({}, document.title, url.pathname + (query ? `?${query}` : '') + url.hash)
}

async function handleEmailVerificationQuery() {
  const params = new URLSearchParams(window.location.search)
  const token = params.get('verify_email')
  if (!token) {
    return
  }
  removeQueryParam('verify_email')
  const result = await verifyEmail(token)
  if (!result.ok) {
    ElMessage.error(result.msg || t('auth.verifyEmailFailed'))
    return
  }
  ElMessage.success(t('auth.verifyEmailSuccess'))
}

function handlePasswordResetQuery() {
  const params = new URLSearchParams(window.location.search)
  const token = params.get('reset_password')
  if (!token) {
    return
  }
  removeQueryParam('reset_password')
  resetToken.value = token
  resetPasswordVisible.value = true
}

async function checkKeycloakBindPending() {
  const params = new URLSearchParams(window.location.search)
  if (params.get('keycloak_bind') !== '1') {
    return
  }
  try {
    const { ok, data } = await apiRequest('/api/auth/keycloak/pending')
    if (!ok || data?.code !== 0) {
      clearKeycloakBindQuery()
      ElMessage.error(t('auth.keycloakBindExpired'))
      return
    }
    keycloakBindUsername.value = data.data.username
    keycloakBindVisible.value = true
  } catch {
    clearKeycloakBindQuery()
  }
}

function clearKeycloakBindQuery() {
  removeQueryParam('keycloak_bind')
}

function handleKeycloakBindClosed() {
  keycloakBindVisible.value = false
  clearKeycloakBindQuery()
}

async function handleKeycloakBound() {
  clearKeycloakBindQuery()
  await fetchMe()
}

function startKeycloakLink() {
  window.location.href = '/api/auth/keycloak/link'
}

async function handleKeycloakUnlink() {
  const result = await unlinkKeycloak()
  if (!result.ok) {
    ElMessage.error(result.msg)
    return
  }
  ElMessage.success(t('auth.keycloakUnlinkSuccess'))
}

async function handleResendVerification() {
  const result = await resendVerification()
  if (!result.ok) {
    ElMessage.error(result.msg)
    return
  }
  ElMessage.success(t('auth.verificationResent'))
}

function openAuth(mode = 'login') {
  authDialogMode.value = mode
  authDialogVisible.value = true
}

function openForgotPassword() {
  forgotPasswordVisible.value = true
}

function openResendVerification() {
  resendVerificationVisible.value = true
}

function handleBackToLogin() {
  forgotPasswordVisible.value = false
  resendVerificationVisible.value = false
  openAuth('login')
}

function handleResetSuccess() {
  resetPasswordVisible.value = false
  resetToken.value = ''
  openAuth('login')
}

async function handleLogout() {
  await logout()
  ElMessage.success(t('auth.logoutSuccess'))
}

function handleUnauthorized() {
  myLinksVisible.value = false
  fetchMe()
  openAuth('login')
}
</script>

<template>
  <div class="home">
    <LanguageSelector />
    <div class="user-nav">
      <template v-if="authState.user">
        <span class="username">{{ authState.user.username }}</span>
        <el-button text @click="myLinksVisible = true">{{ $t('nav.myLinks') }}</el-button>
        <el-button
          v-if="authState.user.has_password"
          text
          @click="changePasswordVisible = true"
        >
          {{ $t('nav.changePassword') }}
        </el-button>
        <el-button
          v-if="authState.user.email && !authState.user.email_verified && publicConfig.email_enabled"
          text
          type="warning"
          @click="handleResendVerification"
        >
          {{ $t('auth.resendVerification') }}
        </el-button>
        <template v-if="publicConfig.keycloak_enabled">
          <el-button
            v-if="!authState.user.keycloak_linked"
            text
            type="primary"
            @click="startKeycloakLink"
          >
            {{ $t('auth.keycloakLink') }}
          </el-button>
          <el-button
            v-else-if="authState.user.has_password"
            text
            type="warning"
            @click="handleKeycloakUnlink"
          >
            {{ $t('auth.keycloakUnlink') }}
          </el-button>
        </template>
        <el-button text @click="handleLogout">{{ $t('nav.logout') }}</el-button>
      </template>
      <template v-else>
        <el-button text @click="openAuth('login')">{{ $t('nav.login') }}</el-button>
        <el-button
          v-if="canRegister"
          type="primary"
          plain
          @click="openAuth('register')"
        >
          {{ $t('nav.register') }}
        </el-button>
      </template>
    </div>
    <div class="content">
      <h1 class="title">{{ pageTitle }}</h1>
      <p class="subtitle">{{ $t('app.subtitle') }}</p>
      <UrlForm
        :require-login="publicConfig.require_login"
        :is-logged-in="isLoggedIn"
        @login-required="openAuth('login')"
      />
    </div>
    <AppFooter />

    <AuthDialog
      v-model="authDialogVisible"
      :initial-mode="authDialogMode"
      :allow-registration="canRegister"
      :require-email-verification="publicConfig.require_email_verification"
      :email-enabled="publicConfig.email_enabled"
      :keycloak-enabled="publicConfig.keycloak_enabled"
      @forgot-password="openForgotPassword"
      @resend-verification="openResendVerification"
    />
    <ForgotPasswordDialog
      v-model="forgotPasswordVisible"
      @back-to-login="handleBackToLogin"
    />
    <ResendVerificationDialog
      v-model="resendVerificationVisible"
      @back-to-login="handleBackToLogin"
    />
    <ResetPasswordDialog
      v-model="resetPasswordVisible"
      :token="resetToken"
      @success="handleResetSuccess"
    />
    <ChangePasswordDialog v-model="changePasswordVisible" />
    <MyLinksDialog
      v-model="myLinksVisible"
      @unauthorized="handleUnauthorized"
    />
    <KeycloakBindDialog
      v-model="keycloakBindVisible"
      :username="keycloakBindUsername"
      @bound="handleKeycloakBound"
      @cancelled="handleKeycloakBindClosed"
    />
  </div>
</template>

<style scoped>
.home {
  position: relative;
  min-height: 100vh;
  display: flex;
  flex-direction: column;
}

.user-nav {
  position: absolute;
  top: 16px;
  left: 16px;
  z-index: 100;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
}

.username {
  margin-right: 4px;
  font-size: 14px;
  color: #606266;
}

.content {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 40px 20px;
}

.title {
  font-size: 28px;
  font-weight: 600;
  color: #303133;
  margin-bottom: 8px;
}

.subtitle {
  font-size: 16px;
  color: #909399;
  margin-bottom: 32px;
}
</style>
