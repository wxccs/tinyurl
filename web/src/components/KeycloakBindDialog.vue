<script setup>
import { shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuth } from '../composables/useAuth'

const visible = defineModel({ type: Boolean, default: false })
const props = defineProps({
  username: { type: String, default: '' },
})
const emit = defineEmits(['bound', 'cancelled'])

const { t } = useI18n()
const { bindKeycloak } = useAuth()

const password = shallowRef('')
const submitting = shallowRef(false)

watch(visible, (open) => {
  if (open) {
    password.value = ''
  }
})

async function submit() {
  if (!password.value) {
    ElMessage.warning(t('auth.passwordRequired'))
    return
  }
  submitting.value = true
  try {
    const result = await bindKeycloak(password.value)
    if (!result.ok) {
      ElMessage.error(result.msg)
      return
    }
    ElMessage.success(t('auth.keycloakBindSuccess'))
    visible.value = false
    emit('bound', result.user)
  } finally {
    submitting.value = false
  }
}

function handleClosed() {
  if (!visible.value) {
    emit('cancelled')
  }
}
</script>

<template>
  <el-dialog
    v-model="visible"
    :title="$t('auth.keycloakBindTitle')"
    width="min(420px, 92vw)"
    destroy-on-close
    @closed="handleClosed"
  >
    <p class="bind-message">
      {{ $t('auth.keycloakBindMessage', { username: props.username }) }}
    </p>
    <el-form label-position="top" @submit.prevent="submit">
      <el-form-item :label="$t('auth.password')">
        <el-input
          v-model="password"
          type="password"
          show-password
          :placeholder="$t('auth.passwordPlaceholder')"
          autocomplete="current-password"
          @keyup.enter="submit"
        />
      </el-form-item>
      <el-button
        type="primary"
        class="submit-button"
        :loading="submitting"
        @click="submit"
      >
        {{ $t('auth.keycloakBindButton') }}
      </el-button>
    </el-form>
  </el-dialog>
</template>

<style scoped>
.bind-message {
  margin-bottom: 16px;
  color: #606266;
  line-height: 1.6;
}

.submit-button {
  width: 100%;
}
</style>
