<script setup>
import { shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuth } from '../composables/useAuth'

const visible = defineModel({ type: Boolean, default: false })
const emit = defineEmits(['back-to-login'])
const { t } = useI18n()
const { resendVerification } = useAuth()

const email = shallowRef('')
const submitting = shallowRef(false)

watch(visible, (open) => {
  if (open) {
    email.value = ''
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
    const result = await resendVerification(value)
    if (!result.ok) {
      ElMessage.error(result.msg)
      return
    }
    ElMessage.success(t('auth.verificationResent'))
    visible.value = false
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
    :title="$t('auth.resendVerification')"
    width="min(420px, 92vw)"
    destroy-on-close
  >
    <p class="hint">{{ $t('auth.resendVerificationDescription') }}</p>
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
        {{ $t('auth.resendVerification') }}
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
