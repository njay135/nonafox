/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useQueryClient } from '@tanstack/react-query'
import { Link2 } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import type {
  AccountSecurityResult,
  BindingItem,
} from '@/features/profile/types'
import type { useAccountSecurity } from '@/features/security/hooks/use-account-security'
import { api } from '@/lib/api'
import {
  applyAuthRotation,
  clearAuthenticatedClientState,
} from '@/lib/auth-session'
import { handleServerError } from '@/lib/handle-server-error'
import { authRequestOptions, authResult } from '@/lib/secure-verification'

import { redirectToRedFox, suppressNonaLogin } from './navigation'

type Binding = AccountSecurityResult & {
  bound: boolean
  subject?: string
  username?: string
  login_url?: string
}
const path = '/api/user/auth/nona'
function readBinding(signal: AbortSignal, preview = false) {
  return authResult<Binding>(
    api.post(
      `${path}/binding`,
      {},
      {
        ...authRequestOptions,
        signal,
        params: { preview },
        disableDuplicate: true,
      }
    )
  )
}

export function useNonaBinding(
  enabled: boolean,
  security: ReturnType<typeof useAccountSecurity>,
  onUpdate: () => void
) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [binding, setBinding] = useState<Binding>()
  const [target, setTarget] = useState<Binding>()
  const refresh = useCallback((signal: AbortSignal) => {
    void readBinding(signal)
      .then((result) => {
        if (!signal.aborted) setBinding(result)
      })
      .catch((error) => {
        if (!signal.aborted) handleServerError(error)
      })
  }, [])
  useEffect(() => {
    setTarget(undefined)
    setBinding(undefined)
    if (!enabled) return
    const controller = new AbortController()
    refresh(controller.signal)
    return () => controller.abort()
  }, [enabled, security.sessionKey, refresh])
  const prepare = async () => {
    const account = await security.run((signal) => readBinding(signal, true))
    if (!account) return
    if (account.login_url) {
      redirectToRedFox(account.login_url)
      return
    }
    setTarget(account)
  }
  const confirm = async () => {
    if (!target?.subject) return
    const { subject, bound } = target
    setTarget(undefined)
    const result = await security.run(async (signal) => {
      const proof = await security.verify(
        {
          scope: bound ? 'account.binding.unbind' : 'account.binding.bind',
          context: { redfox_subject: subject },
        },
        signal
      )
      const outcome = await authResult<
        AccountSecurityResult & { signed_out?: boolean }
      >(
        api.post(
          `${path}/${bound ? 'unbind' : 'bind'}`,
          {},
          {
            ...authRequestOptions,
            headers: { 'X-Security-Proof': proof },
            signal,
          }
        )
      )
      signal.throwIfAborted()
      if (!outcome.signed_out) applyAuthRotation(outcome)
      return outcome
    })
    if (!result) return
    if (result.signed_out) {
      suppressNonaLogin()
      clearAuthenticatedClientState(queryClient)
      window.location.replace('/sign-in')
      return
    }
    toast.success(bound ? t('Unbound successfully') : t('Binding successful!'))
    setBinding({ bound: !bound, subject: bound ? undefined : subject })
    onUpdate()
  }
  const item: BindingItem = {
    id: 'nona',
    label: t('RedFox'),
    icon: Link2,
    isEnabled: enabled,
    isBound: !!binding?.bound,
    value: binding?.subject,
    onBind: () => void prepare(),
  }
  const dialog = target ? (
    <ConfirmDialog
      open
      onOpenChange={(open) => {
        if (!open) setTarget(undefined)
      }}
      title={target.bound ? t('Confirm Unbind') : t('Continue account binding')}
      desc={
        target.bound
          ? t(
              'Are you sure you want to unbind {{provider}}? You will no longer be able to log in via this method.',
              { provider: t('RedFox') }
            )
          : t('Link RedFox account {{username}} to this account?', {
              username: target.username,
            })
      }
      confirmText={target.bound ? t('Unbind') : t('Bind')}
      destructive={target.bound}
      handleConfirm={() => void confirm()}
    />
  ) : null
  return { item, dialog }
}
