<script setup>
import { shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuth } from '../composables/useAuth'

const visible = defineModel({ type: Boolean, default: false })
const emit = defineEmits(['back-to-login'])
const { t } = useI18n()
const { forgotPassword } = useAuth()

const email = shallowRef('')
const submitting = shallowRef(false)
const sent = shallowRef(false)

watch(visible, (open) => {
  if (open) {
    email.value = ''
    sent.value = false
    submitting.value = false
  }
})

async function submit() {
  const value = email.value.trim()
  if (!value) {
    ElMessage.warning(t('auth.emailRequired'))
    return
  }
  submitting.value = true
  try {
    const result = await forgotPassword(value)
    if (!result.ok) {
      ElMessage.error(result.msg)
      return
    }
    sent.value = true
    ElMessage.success(t('auth.forgotSent'))
  } finally {
    submitting.value = false
  }
}

function backToLogin() {
  visible.value = false
  emit('back-to-login')
}
</script>

<template>
  <el-dialog
    v-model="visible"
    :title="$t('auth.forgotTitle')"
    width="min(420px, 92vw)"
    destroy-on-close
  >
    <p class="hint">{{ $t('auth.forgotDescription') }}</p>
    <el-form label-position="top" @submit.prevent="submit">
      <el-form-item :label="$t('auth.email')">
        <el-input
          v-model="email"
          type="email"
          :placeholder="$t('auth.emailPlaceholder')"
          autocomplete="email"
          @keyup.enter="submit"
        />
      </el-form-item>
      <el-button
        type="primary"
        class="submit-button"
        :loading="submitting"
        @click="submit"
      >
        {{ $t('auth.sendResetLink') }}
      </el-button>
      <el-button text class="back-button" @click="backToLogin">
        {{ $t('auth.backToLogin') }}
      </el-button>
    </el-form>
  </el-dialog>
</template>

<style scoped>
.hint {
  margin-bottom: 16px;
  color: #606266;
  line-height: 1.6;
}

.submit-button {
  width: 100%;
}

.back-button {
  width: 100%;
  margin: 8px 0 0;
}
</style>
