import { installWindowPolicy } from './lib/windowPolicy'
import { installNativeMenu } from './lib/nativeMenu'
import './app.css'
import { initI18n } from './lib/i18n'
import { installMotionSetting } from './lib/motionSetting.svelte'
import ComposerApp from './ComposerApp.svelte'
import { mount } from 'svelte'

// Initialize i18n and wait for locale to load before mounting
// ($_ throws if called before the locale is ready)
async function bootstrap() {
  installWindowPolicy()
  installMotionSetting()
  await waitForRuntime()
  await initI18n()
  installNativeMenu()
  mount(ComposerApp, { target: document.getElementById('app')! })
}

function waitForRuntime(): Promise<void> {
  return new Promise(resolve => {
    const startedAt = performance.now()
    const check = () => {
      const runtime = (window as unknown as { runtime?: { EventsOn?: unknown } }).runtime
      if (runtime?.EventsOn || performance.now() - startedAt > 2000) {
        resolve()
        return
      }
      requestAnimationFrame(check)
    }
    check()
  })
}

bootstrap()
