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
import i18n from 'i18next'
import type { BackendModule } from 'i18next'
import LanguageDetector from 'i18next-browser-languagedetector'
import { initReactI18next } from 'react-i18next'

import {
  convertDetectedLanguage,
  normalizeInterfaceLanguage,
} from './languages'
import type { InterfaceLanguageCode } from './languages'

type LocaleModule = { default: { translation: Record<string, string> } }

// RewFa: the nine locale bundles total ~6.4 MB. Import them lazily so the
// entry chunk only downloads the active language (plus the English fallback)
// instead of shipping every locale up front.
const LOCALE_LOADERS: Record<InterfaceLanguageCode, () => Promise<LocaleModule>> = {
  zhCN: () => import('./locales/zh.json'),
  en: () => import('./locales/en.json'),
  fr: () => import('./locales/fr.json'),
  ru: () => import('./locales/ru.json'),
  ja: () => import('./locales/ja.json'),
  vi: () => import('./locales/vi.json'),
  zhTW: () => import('./locales/zh-TW.json'),
  ug: () => import('./locales/ug.json'),
  kk: () => import('./locales/kk.json'),
}

const localeBackend: BackendModule = {
  type: 'backend',
  init() {
    /* no-op */
  },
  read(language, _namespace, callback) {
    const loader = LOCALE_LOADERS[language as InterfaceLanguageCode]
    if (!loader) {
      callback(new Error('Unsupported language: ' + language), null)
      return
    }
    loader()
      .then((module) => callback(null, module.default.translation))
      .catch((error: unknown) =>
        callback(error instanceof Error ? error : new Error(String(error)), null)
      )
  },
}

// RewFa: keep the document language attribute in sync with the UI language.
function syncHtmlLang(language?: string) {
  if (typeof document === 'undefined') return
  const code = normalizeInterfaceLanguage(language || i18n.language)
  document.documentElement.lang =
    code === 'zhCN' ? 'zh-CN' : code === 'zhTW' ? 'zh-TW' : code
}

i18n.on('languageChanged', syncHtmlLang)

let initPromise: Promise<void> | null = null

export function initI18n(): Promise<void> {
  if (!initPromise) {
    initPromise = i18n
      .use(LanguageDetector)
      .use(localeBackend)
      .use(initReactI18next)
      .init({
        fallbackLng: 'en',
        supportedLngs: ['en', 'zhCN', 'fr', 'ru', 'ja', 'vi', 'zhTW', 'ug', 'kk'],
        load: 'currentOnly',
        preload: ['en'],
        nsSeparator: false, // Allow literal colons in keys (e.g., URLs, labels)
        debug: import.meta.env.DEV,
        interpolation: {
          escapeValue: false, // not needed for react as it escapes by default
        },
        detection: {
          order: ['localStorage', 'navigator'],
          caches: ['localStorage'],
          // Browsers report zh-CN/zh-TW/zh; map them onto our zhCN/zhTW
          // codes (non-Chinese codes pass through for normal supportedLngs matching).
          convertDetectedLanguage,
        },
      })
      .then(() => {
        syncHtmlLang(i18n.language)
      })
  }
  return initPromise
}

export default i18n
