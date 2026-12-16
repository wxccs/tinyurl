<script setup>
import { shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiRequest } from '../api'
import { formatDateTime } from '../utils/date'

const props = defineProps({
  requireLogin: { type: Boolean, default: false },
  isLoggedIn: { type: Boolean, default: false },
})
const emit = defineEmits(['loginRequired'])

const { t } = useI18n()

const url = shallowRef('')
const expiresAt = shallowRef(null)
const result = shallowRef('')
const resultExpiresAt = shallowRef(null)
const loading = shallowRef(false)
const copied = shallowRef(false)

function disablePast(date) {
  const startOfToday = new Date()
  startOfToday.setHours(0, 0, 0, 0)
  return date.getTime() < startOfToday.getTime()
}

async function handleSubmit() {
  if (props.requireLogin && !props.isLoggedIn) {
    ElMessage.warning(t('form.loginRequired'))
    emit('loginRequired')
    return
  }

  if (!url.value.trim()) {
    ElMessage.warning(t('error.emptyUrl'))
    return
  }

  try {
    new URL(url.value)
  } catch {
    ElMessage.warning(t('error.invalidUrl'))
    return
  }

  loading.value = true
  result.value = ''
  resultExpiresAt.value = null

  try {
    const payload = { url: url.value }
    if (expiresAt.value) {
      payload.expires_at = new Date(expiresAt.value).toISOString()
    }
    const { ok, status, data } = await apiRequest('/api/shorten', {
      method: 'POST',
      body: payload,
    })

    if (status === 401) {
      ElMessage.warning(t('form.loginRequired'))
      emit('loginRequired')
      return
    }
    if (!ok || data?.code !== 0) {
      ElMessage.error(data?.msg || t('error.generateFailed'))
      return
    }
    result.value = data.data.short_url
    resultExpiresAt.value = data.data.expires_at || null
  } catch {
    ElMessage.error(t('error.generateFailed'))
  } finally {
    loading.value = false
  }
}

async function copyUrl() {
  try {
    await navigator.clipboard.writeText(result.value)
    copied.value = true
    setTimeout(() => { copied.value = false }, 2000)
  } catch {
    ElMessage.error('Copy failed')
  }
}
</script>

<template>
  <div class="url-form">
    <el-form @submit.prevent="handleSubmit">
      <el-form-item>
        <el-input
          v-model="url"
          :placeholder="$t('form.placeholder')"
          size="large"
          clearable
          @keyup.enter="handleSubmit"
        >
          <template #append>
            <el-button type="primary" @click="handleSubmit" :loading="loading">
              {{ $t('form.button') }}
            </el-button>
          </template>
        </el-input>
      </el-form-item>
      <el-form-item class="expiry-item">
        <el-date-picker
          v-model="expiresAt"
          type="datetime"
          class="expiry-picker"
          :placeholder="$t('form.expiresAtPlaceholder')"
          :disabled-date="disablePast"
          clearable
        />
      </el-form-item>
    </el-form>

    <div v-if="result" class="result">
      <el-divider />
      <p class="result-label">{{ $t('result.shortUrl') }}</p>
      <el-input
        :model-value="result"
        size="large"
        readonly
      >
        <template #append>
          <el-button @click="copyUrl">
            {{ copied ? $t('form.copied') : $t('form.copy') }}
          </el-button>
        </template>
      </el-input>
      <p v-if="resultExpiresAt" class="result-expiry">
        {{ $t('form.expiresAt') }}: {{ formatDateTime(resultExpiresAt) }}
      </p>
    </div>
  </div>
</template>

<style scoped>
.url-form {
  width: 100%;
  max-width: 600px;
}

.expiry-item {
  margin-top: -8px;
}

.expiry-picker {
  width: 100%;
}

.result {
  text-align: left;
}

.result-label {
  margin-bottom: 8px;
  font-weight: 500;
  color: #606266;
}

.result-expiry {
  margin-top: 8px;
  font-size: 13px;
  color: #909399;
}
</style>
