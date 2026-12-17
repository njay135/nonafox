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
import { useCallback, useEffect, useRef, useState } from 'react'

import { useAuthRedirect } from '@/features/auth/hooks/use-auth-redirect'
import { api } from '@/lib/api'
import { handleServerError } from '@/lib/handle-server-error'
import {
  AuthOperationError,
  authRequestOptions,
  authResult,
} from '@/lib/secure-verification'
import { useAuthStore } from '@/stores/auth-store'

import { pendingKey, redirectToRedFox, redFoxLogoutKey } from './navigation'

export function useNonaLogin(
  enabled: boolean,
  automatic: boolean,
  consentRequired: boolean,
  redirectTo?: string
) {
  const { handleLoginResult } = useAuthRedirect()
  const [pending, setPending] = useState(false)
  const inFlight = useRef(false)
  const attempted = useRef(false)
  const signIn = useCallback(
    async (auto = false, returning = false) => {
      if (
        !enabled ||
        inFlight.current ||
        useAuthStore.getState().auth.session
      ) {
        return
      }
      inFlight.current = true
      setPending(true)
      try {
        const result = await authResult<{
          login_url?: string
          skipped?: boolean
        }>(
          api.post(
            '/api/user/auth/nona/login',
            { auto },
            {
              ...authRequestOptions,
              skipAuthRefresh: true,
              disableDuplicate: true,
            }
          ),
          'Login failed'
        )
        if (result.skipped || useAuthStore.getState().auth.session) return
        if (result.login_url) {
          if (auto) return
          if (returning) {
            throw new AuthOperationError('RedFox sign-in required.')
          }
          try {
            sessionStorage.setItem(pendingKey, String(Date.now()))
          } catch {
            /* A second manual click can complete login. */
          }
          redirectToRedFox(result.login_url)
          return
        }
        await handleLoginResult(result, redirectTo)
        try {
          localStorage.removeItem(redFoxLogoutKey)
        } catch {
          /* Storage is optional for manual sign-in. */
        }
      } catch (error) {
        if (!auto) {
          handleServerError(AuthOperationError.from(error, 'Login failed'))
        }
      } finally {
        inFlight.current = false
        setPending(false)
      }
    },
    [enabled, handleLoginResult, redirectTo]
  )

  useEffect(() => {
    if (!enabled || attempted.current) return
    attempted.current = true
    try {
      const started = Number(sessionStorage.getItem(pendingKey))
      sessionStorage.removeItem(pendingKey)
      if (consentRequired) return
      const age = Date.now() - started
      if (started > 0 && age >= 0 && age < 10 * 60 * 1000) {
        void signIn(false, true)
      } else if (automatic && !localStorage.getItem(redFoxLogoutKey)) {
        void signIn(true)
      }
    } catch {
      /* Do not try silent login if logout preferences cannot be read. */
    }
  }, [enabled, automatic, consentRequired, signIn])
  return { pending, signIn }
}
