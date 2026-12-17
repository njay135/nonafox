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
import { zodResolver } from '@hookform/resolvers/zod'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'

import {
  SettingsForm,
  SettingsSwitchItem,
  SettingsSwitchContent,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'
import type { AuthSettings } from '../types'

const schema = z.object({
  enabled: z.boolean(),
  auto_login: z.boolean(),
  auto_create: z.boolean(),
  base_url: z.url().startsWith('https://redfox.hk/'),
  login_url: z.url().startsWith('https://redfox.hk/'),
  cookie_name: z.string().regex(/^(?:__Secure-)?red_hu_key$/),
})
type Fields = z.infer<typeof schema>

export function NonaSection({ settings }: { settings: AuthSettings }) {
  const { t } = useTranslation()
  const update = useUpdateOption()
  const defaults: Fields = {
    enabled: settings['nona.enabled'],
    auto_login: settings['nona.auto_login'],
    auto_create: settings['nona.auto_create'],
    base_url: settings['nona.base_url'],
    login_url: settings['nona.login_url'],
    cookie_name: settings['nona.cookie_name'],
  }
  const form = useForm<Fields>({
    resolver: zodResolver(schema),
    values: defaults,
  })
  const save = form.handleSubmit(async (values) => {
    const keys: (keyof Fields)[] = [
      'base_url',
      'login_url',
      'cookie_name',
      'auto_create',
      'auto_login',
    ]
    if (values.enabled) keys.push('enabled')
    else keys.unshift('enabled')
    for (const key of keys) {
      if (values[key] !== defaults[key]) {
        await update.mutateAsync({ key: `nona.${key}`, value: values[key] })
      }
    }
  })
  const switches = [
    [
      'enabled',
      t('RedFox sign-in'),
      t(
        'Requires HTTPS and a shared RedFox cookie. Other sign-in methods are configured separately.'
      ),
    ],
    [
      'auto_create',
      t('Create a standard account on first sign-in'),
      t('When disabled, only linked accounts can sign in with RedFox.'),
    ],
    [
      'auto_login',
      t('Try RedFox automatically'),
      t('If RedFox is signed out, show the sign-in page without redirecting.'),
    ],
  ] as const
  const inputs = [
    ['base_url', t('RedFox API base URL')],
    ['login_url', t('RedFox sign-in URL')],
    ['cookie_name', t('Session cookie name')],
  ] as const
  return (
    <SettingsSection title={t('RedFox sign-in')}>
      <Form {...form}>
        <SettingsForm onSubmit={save} autoComplete='off'>
          <SettingsPageFormActions
            onSave={save}
            isSaving={form.formState.isSubmitting}
          />
          {switches.map(([name, label, description]) => (
            <FormField
              key={name}
              control={form.control}
              name={name}
              render={({ field }) => (
                <SettingsSwitchItem>
                  <SettingsSwitchContent>
                    <FormLabel>{label}</FormLabel>
                    <FormDescription>{description}</FormDescription>
                  </SettingsSwitchContent>
                  <FormControl>
                    <Switch
                      checked={field.value}
                      onCheckedChange={field.onChange}
                    />
                  </FormControl>
                </SettingsSwitchItem>
              )}
            />
          ))}
          {inputs.map(([name, label]) => (
            <FormField
              key={name}
              control={form.control}
              name={name}
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{label}</FormLabel>
                  <FormControl>
                    <Input {...field} />
                  </FormControl>
                  <FormMessage />
                </FormItem>
              )}
            />
          ))}
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
