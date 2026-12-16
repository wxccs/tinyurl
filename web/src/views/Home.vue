<script setup>
import { computed, onMounted, reactive, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiRequest } from '../api'
import { useAuth } from '../composables/useAuth'
import AuthDialog from '../components/AuthDialog.vue'
import KeycloakBindDialog from '../components/KeycloakBindDialog.vue'
import MyLinksDialog from '../components/MyLinksDialog.vue'
import UrlForm from '../components/UrlForm.vue'
import AppFooter from '../components/AppFooter.vue'
import LanguageSelector from '../components/LanguageSelector.vue'

const { t } = useI18n()
const { state: authState, fetchMe, logout, unlinkKeycloak } = useAuth()

const pageTitle = shallowRef(t('app.title'))
const publicConfig = reactive({
  require_login: false,
  allow_registration: true,
  keycloak_enabled: false,
})
const authDialogVisible = shallowRef(false)
const authDialogMode = shallowRef('login')
const myLinksVisible = shallowRef(false)
const keycloakBindVisible = shallowRef(false)
const keycloakBindUsername = shallowRef('')

const isLoggedIn = computed(() => !!authState.user)

onMounted(async () => {
  try {
    const { ok, data } = await apiRequest('/api/config')
    if (ok && data?.code === 0 && data.data) {
      if (data.data.title) {
        pageTitle.value = data.data.title
        document.title = data.data.title
      }
      publicConfig.require_login = !!data.data.require_login
      publicConfig.allow_registration = data.data.allow_registration !== false
      publicConfig.keycloak_enabled = !!data.data.keycloak_enabled
    }
  } catch {
    // ignore config load failure, fall back to defaults
  }
  await fetchMe()
  await checkKeycloakBindPending()
})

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
  window.history.replaceState({}, document.title, window.location.pathname)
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

function openAuth(mode = 'login') {
  authDialogMode.value = mode
  authDialogVisible.value = true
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
          v-if="publicConfig.allow_registration"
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
      :allow-registration="publicConfig.allow_registration"
      :keycloak-enabled="publicConfig.keycloak_enabled"
    />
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
