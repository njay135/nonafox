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
import { AuthOperationError } from '@/lib/secure-verification'

export const pendingKey = 'nona.redfox.return'
export const redFoxLogoutKey = 'nona.redfox.signedOut'

export function suppressNonaLogin() {
  try {
    localStorage.setItem(redFoxLogoutKey, '1')
    sessionStorage.removeItem(pendingKey)
  } catch {
    /* Auto-login also stops when storage is blocked. */
  }
}

export function redirectToRedFox(target: string) {
  const url = new URL(target)
  if (url.origin !== 'https://redfox.hk' || url.username || url.password) {
    throw new AuthOperationError('Login failed')
  }
  window.location.assign(url.href)
}
