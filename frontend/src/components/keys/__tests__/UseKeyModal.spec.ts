import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string) => key
  })
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({
    copyToClipboard: vi.fn().mockResolvedValue(true)
  })
}))

import UseKeyModal from '../UseKeyModal.vue'

describe('UseKeyModal', () => {
  it('offers the Windows desktop client without embedding the selected API key in its link', () => {
    const wrapper = mount(UseKeyModal, {
      props: { show: true, apiKey: 'sk-download-test', baseUrl: 'https://example.test', platform: 'anthropic' },
      global: { stubs: { BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' }, Icon: { template: '<span />' } } }
    })
    const download = wrapper.get('a[href="/downloads/luoyeai-windows-x64.exe"]')
    expect(download.attributes('download')).toBe('LuoyeAI-0.8.1-Windows-x64-Setup.exe')
    expect(download.text()).toContain('keys.downloadLuoyeAi')
    expect(download.attributes('href')).not.toContain('sk-download-test')
    expect(wrapper.text()).toContain('keys.luoyeAiDownloadHint')
    expect(wrapper.findAll('pre code').length).toBeGreaterThan(0)
    wrapper.unmount()
  })

  it.each(['anthropic', 'grok'])('preserves Claude attribution for %s shell and settings variants', async (platform) => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-claude-test',
        baseUrl: 'https://example.com/v1',
        platform: platform as 'anthropic' | 'grok'
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    for (const [shell, expectedLine] of [
      ['macOS / Linux', 'export CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1'],
      ['Windows CMD', 'set CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1'],
      ['PowerShell', '$env:CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1']
    ]) {
      const shellTab = wrapper.findAll('button').find((button) => button.text().trim() === shell)
      expect(shellTab).toBeDefined()
      if (shell !== 'macOS / Linux') {
        await shellTab!.trigger('click')
        await nextTick()
      }

      const codeBlocks = wrapper.findAll('pre code').map((code) => code.text())
      const allCode = codeBlocks.join('\n')
      const settingsText = codeBlocks.find((content) => content.trimStart().startsWith('{'))
      expect(settingsText).toBeDefined()
      const settings = JSON.parse(settingsText!)

      expect(codeBlocks[0]).toContain(expectedLine)
      expect(allCode).not.toContain('CLAUDE_CODE_ATTRIBUTION_HEADER')
      expect(settings.env.CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC).toBe('1')
      expect(settings.env).not.toHaveProperty('CLAUDE_CODE_ATTRIBUTION_HEADER')
    }
  })

  it('normalizes trailing slashes in Codex config.toml', () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-test',
        baseUrl: 'https://ai.3zapi.top/',
        platform: 'openai'
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    const codeBlocks = wrapper.findAll('pre code')
    expect(codeBlocks[0].text()).toContain('base_url = "https://ai.3zapi.top"')
    expect(codeBlocks[0].text()).not.toContain('base_url = "https://ai.3zapi.top/"')
  })

  it('renders current Codex defaults for HTTP and WebSocket configs', async () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-test',
        baseUrl: 'https://ai.3zapi.top',
        platform: 'openai'
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    const assertCurrentDefaults = (config: string) => {
      expect(config).toContain('model = "gpt-6.1-sol"')
      expect(config).toContain('review_model = "gpt-6.1-sol"')
      expect(config).toContain('model_reasoning_effort = "xhigh"')
      expect(config).toContain('name = "3Z API"')
      expect(config).toContain('wire_api = "responses"')
      expect(config).toContain('requires_openai_auth = true')
      expect(config).toContain('request_max_retries = 0')
      expect(config).toContain('stream_max_retries = 1')
      expect(config).not.toContain('model = "gpt-5.4"')
      expect(config).not.toContain('model_context_window')
      expect(config).not.toContain('model_auto_compact_token_limit')
      expect(config).not.toContain('disable_response_storage')
      expect(config).not.toContain('network_access')
      expect(config).not.toContain('windows_wsl_setup_acknowledged')
    }

    const httpConfig = wrapper.findAll('pre code')[0].text()
    assertCurrentDefaults(httpConfig)
    expect(httpConfig).not.toContain('supports_websockets')
    expect(httpConfig).not.toContain('[features]')
    expect(JSON.parse(wrapper.findAll('pre code')[1].text())).toEqual({ OPENAI_API_KEY: 'sk-test' })

    const wsTab = wrapper.findAll('button').find((button) =>
      button.text().includes('keys.useKeyModal.cliTabs.codexCliWs')
    )
    expect(wsTab).toBeDefined()
    await wsTab!.trigger('click')
    await nextTick()

    const wsConfig = wrapper.findAll('pre code')[0].text()
    assertCurrentDefaults(wsConfig)
    expect(wsConfig).toContain('supports_websockets = true')
    expect(wsConfig).toContain('responses_websockets_v2 = true')

    const windowsTab = wrapper.findAll('button').find((button) =>
      button.text().trim() === 'Windows'
    )
    expect(windowsTab).toBeDefined()
    await windowsTab!.trigger('click')
    await nextTick()
    expect(wrapper.findAll('pre code')[0].text()).toBe(wsConfig)
    expect(wrapper.text()).toContain('%userprofile%\\.codex/config.toml')

    const codexTab = wrapper.findAll('button').find((button) =>
      button.text().trim() === 'keys.useKeyModal.cliTabs.codexCli'
    )
    expect(codexTab).toBeDefined()
    await codexTab!.trigger('click')
    await nextTick()
    expect(wrapper.findAll('pre code')[0].text()).toBe(httpConfig)
  })

  it('renders GPT-5.4 mini entry in OpenCode config', async () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-test',
        baseUrl: 'https://example.com/v1',
        platform: 'openai'
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    const opencodeTab = wrapper.findAll('button').find((button) =>
      button.text().includes('keys.useKeyModal.cliTabs.opencode')
    )

    expect(opencodeTab).toBeDefined()
    await opencodeTab!.trigger('click')
    await nextTick()

    const codeBlock = wrapper.find('pre code')
    expect(codeBlock.exists()).toBe(true)
    expect(codeBlock.text()).toContain('"name": "GPT-5.4 Mini"')
    expect(codeBlock.text()).not.toContain('"name": "GPT-5.4 Nano"')
  })

  it('generates OpenCode config for GPT-5.6 and GPT-6 Astra max variants', async () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-test',
        baseUrl: 'https://example.com/v1',
        platform: 'openai'
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    const opencodeTab = wrapper.findAll('button').find((button) =>
      button.text().includes('keys.useKeyModal.cliTabs.opencode')
    )
    expect(opencodeTab).toBeDefined()
    await opencodeTab!.trigger('click')
    await nextTick()

    const parsed = JSON.parse(wrapper.find('pre code').text())
    const models = parsed.provider.openai.models
    const expectedNames = {
      'gpt-5.6': 'GPT-5.6 (Sol)',
      'gpt-5.6-sol': 'GPT-5.6 Sol',
      'gpt-5.6-terra': 'GPT-5.6 Terra',
      'gpt-5.6-luna': 'GPT-5.6 Luna'
    }
    for (const [model, name] of Object.entries(expectedNames)) {
      expect(models[model].name).toBe(name)
      expect(models[model].limit).toEqual({ context: 1050000, output: 128000 })
      expect(Object.keys(models[model].variants)).toEqual(['low', 'medium', 'high', 'xhigh', 'max'])
    }
    expect(models['gpt-6']).toEqual({
      name: 'GPT-6 (Astra)',
      limit: { context: 1050000, output: 128000 },
      options: { store: false },
      variants: { low: {}, medium: {}, high: {}, xhigh: {}, max: {} }
    })
    expect(models['gpt-6-astra']).toEqual({
      name: 'GPT-6 Astra',
      limit: { context: 1050000, output: 128000 },
      options: { store: false },
      variants: { low: {}, medium: {}, high: {}, xhigh: {}, max: {} }
    })
  })

  it('renders OpenAI-compatible config for smart-routed keys without a group', () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-smart',
        baseUrl: 'https://ai.3zapi.top',
        platform: null
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    expect(wrapper.text()).toContain('keys.useKeyModal.smartRoutingTitle')
    expect(wrapper.text()).not.toContain('keys.useKeyModal.noGroupTitle')

    const codeBlocks = wrapper.findAll('pre code')
    expect(codeBlocks.length).toBeGreaterThan(0)
    const codeText = codeBlocks.map((block) => block.text()).join('\n')
    expect(codeText).toContain('base_url = "https://ai.3zapi.top"')
    expect(codeText).toContain('sk-smart')
  })

  it('renders unified access examples when enabled', () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-unified',
        baseUrl: 'https://ai.3zapi.top/v1',
        platform: 'openai',
        unifiedAccess: true
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    expect(wrapper.text()).toContain('keys.useKeyModal.unifiedAccessTitle')
    const codeText = wrapper.findAll('pre code').map((block) => block.text()).join('\n')
    expect(codeText).toContain('/v1/chat/completions')
    expect(codeText).toContain('/v1/images/generations')
    expect(codeText).toContain('/v1/videos/generations')
    expect(codeText).toContain('doubao-seedance-2-0-fast-480p')
    expect(codeText).toContain('sk-unified')
  })

  it('marks video as unavailable for unified keys without video routing', () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-unified',
        baseUrl: 'https://ai.3zapi.top/v1',
        platform: 'openai',
        unifiedAccess: true,
        unifiedCapabilities: {
          chat: true,
          image: true,
          video: false
        }
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    expect(wrapper.text()).toContain('keys.useKeyModal.unifiedAccessVideoUnavailable')
    const codeText = wrapper.findAll('pre code').map((block) => block.text()).join('\n')
    expect(codeText).toContain('/v1/chat/completions')
    expect(codeText).toContain('/v1/images/generations')
    expect(codeText).not.toContain('/v1/videos/generations')
  })

  it.each([
    ['https://ai.3zapi.top', 'https://ai.3zapi.top/v1/chat/completions'],
    ['https://ai.3zapi.top/v1', 'https://ai.3zapi.top/v1/chat/completions'],
    ['https://ai.3zapi.top/v1/', 'https://ai.3zapi.top/v1/chat/completions'],
    ['', 'http://localhost:3000/v1/chat/completions']
  ])('normalizes unified access API base URL from %s', (baseUrl, expectedChatURL) => {
    const originalLocation = window.location
    Object.defineProperty(window, 'location', {
      value: { ...originalLocation, origin: 'http://localhost:3000' },
      configurable: true
    })

    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-unified',
        baseUrl,
        platform: 'openai',
        unifiedAccess: true
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    const codeText = wrapper.findAll('pre code').map((block) => block.text()).join('\n')
    expect(codeText).toContain(`curl ${expectedChatURL}`)
    expect(codeText).not.toContain('/v1/v1/')

    Object.defineProperty(window, 'location', {
      value: originalLocation,
      configurable: true
    })
  })

  it('renders Claude Fable 5 OpenCode config with adaptive thinking', async () => {
    const wrapper = mount(UseKeyModal, {
      props: {
        show: true,
        apiKey: 'sk-test',
        baseUrl: 'https://example.com/v1',
        platform: 'antigravity'
      },
      global: {
        stubs: {
          BaseDialog: {
            template: '<div><slot /><slot name="footer" /></div>'
          },
          Icon: {
            template: '<span />'
          }
        }
      }
    })

    const opencodeTab = wrapper.findAll('button').find((button) =>
      button.text().includes('keys.useKeyModal.cliTabs.opencode')
    )

    expect(opencodeTab).toBeDefined()
    await opencodeTab!.trigger('click')
    await nextTick()

    const claudeConfig = wrapper.findAll('pre code')
      .map((code) => code.text())
      .find((content) => content.includes('"antigravity-claude"'))

    expect(claudeConfig).toBeDefined()
    const parsed = JSON.parse(claudeConfig!)
    const fable51 = parsed.provider['antigravity-claude'].models['claude-fable-5-1']

    expect(fable51.name).toBe('Claude Fable 5.1')
    expect(fable51.limit).toEqual({ context: 1048576, output: 128000 })
    expect(fable51.options.thinking).toEqual({ type: 'adaptive' })
    expect(fable51.options.thinking).not.toHaveProperty('budgetTokens')

    const fable = parsed.provider['antigravity-claude'].models['claude-fable-5']

    expect(fable.name).toBe('Claude Fable 5')
    expect(fable.limit).toEqual({ context: 1048576, output: 128000 })
    expect(fable.options.thinking).toEqual({ type: 'adaptive' })
    expect(fable.options.thinking).not.toHaveProperty('budgetTokens')
  })
})
