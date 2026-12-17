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
import { act, cleanup, renderHook, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { useNonaLogin } from './login'
import { pendingKey, redirectToRedFox, suppressNonaLogin } from './navigation'

const handleLoginResult = vi.hoisted(() => vi.fn())
vi.mock('@/features/auth/hooks/use-auth-redirect', () => ({
  useAuthRedirect: () => ({ handleLoginResult }),
}))

beforeEach(() => {
  vi.spyOn(window, 'localStorage', 'get').mockReturnValue(window.sessionStorage)
  sessionStorage.clear()
  useAuthStore.getState().auth.reset('complete')
})
afterEach(() => {
  cleanup()
  sessionStorage.clear()
  vi.restoreAllMocks()
  handleLoginResult.mockReset()
})

it('does not auto-login after explicit sign-out, but allows a manual challenge', async () => {
  const challenge = { require_verification: true, flow_token: 'challenge' }
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValue({ data: { success: true, data: challenge } })
  sessionStorage.setItem(pendingKey, String(Date.now()))
  suppressNonaLogin()
  const { result } = renderHook(() =>
    useNonaLogin(true, true, false, '/security')
  )
  expect(post).not.toHaveBeenCalled()
  await act(() => result.current.signIn())
  expect(post).toHaveBeenCalledWith(
    '/api/user/auth/nona/login',
    { auto: false },
    expect.anything()
  )
  expect(handleLoginResult).toHaveBeenCalledWith(challenge, '/security')
})

it('does not start when disabled or legal consent is required', () => {
  const post = vi.spyOn(api, 'post')
  renderHook(() => useNonaLogin(false, true, false))
  renderHook(() => useNonaLogin(true, true, true))
  expect(post).not.toHaveBeenCalled()
})

it('tries only once, silently returning control when the provider is unavailable', async () => {
  const post = vi.spyOn(api, 'post').mockRejectedValue(new Error('unavailable'))
  const { result, rerender } = renderHook(
    () => useNonaLogin(true, true, false),
    { reactStrictMode: true }
  )
  await waitFor(() => expect(result.current.pending).toBe(false))
  rerender()
  expect(post).toHaveBeenCalledTimes(1)
  expect(post).toHaveBeenCalledWith(
    '/api/user/auth/nona/login',
    { auto: true },
    expect.anything()
  )
  expect(handleLoginResult).not.toHaveBeenCalled()
})

it('finishes a manual login once on return, even when automatic login is off', async () => {
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValue({
      data: { success: true, data: { access_token: 'result' } },
    })
  sessionStorage.setItem(pendingKey, String(Date.now()))
  const { unmount } = renderHook(() => useNonaLogin(true, false, false))
  await waitFor(() => expect(handleLoginResult).toHaveBeenCalledTimes(1))
  unmount()
  renderHook(() => useNonaLogin(true, false, false))
  expect(post).toHaveBeenCalledTimes(1)
  expect(() =>
    redirectToRedFox('https://redfox.hk.evil.invalid/login')
  ).toThrow()
})
