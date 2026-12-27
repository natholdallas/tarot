import { addComponentsDir, addImportsDir, createResolver, defineNuxtModule } from '@nuxt/kit'
import type { VuetifyModuleOptions } from 'vuetify-nuxt-module'

export default defineNuxtModule({
  meta: {
    name: '@natholdallas/vuetify',
  },

  moduleDependencies: {
    'vuetify-nuxt-module': {
      defaults: <Partial<VuetifyModuleOptions>>{
        moduleOptions: {
          styles: {
            configFile: 'assets/styles/sass/settings.scss',
            cache: true,
            colors: true,
            utilities: true,
            experimental: {
              cache: true,
            },
          },
          prefixComposables: true,
          ssrClientHints: {
            reloadOnFirstRequest: false,
            viewportSize: true,
            prefersColorScheme: true,
            prefersReducedMotion: true,
            prefersColorSchemeOptions: {
              useBrowserThemeOnly: false,
            },
          },
        },
        vuetifyOptions: {
          theme: {
            // default 'system' requires `ssr: false` to avoid hydration warnings
            defaultTheme: 'system',
            // Vuetify 4 must generate `bg-*`/`text-*` color utilities (e.g. `.bg-primary`)
            // for the `color="primary"` prop to work; `utilities: false` disables them
            utilities: true,
          },
          display: {
            mobileBreakpoint: 'md',
            thresholds: {
              xs: 0,
              sm: 600,
              md: 840,
              lg: 1145,
              xl: 1545,
              xxl: 2138,
            },
          },
          defaults: {
            VProgressLinear: {
              role: 'progressbar',
            },
            VTextField: {
              variant: 'outlined',
              clearable: false,
              density: 'comfortable',
            },
            VTextarea: {
              variant: 'outlined',
              density: 'comfortable',
            },
            VNumberInput: {
              inset: true,
              flat: true,
              density: 'comfortable',
              variant: 'outlined',
            },
            VPagination: {
              density: 'comfortable',
            },
            VSelect: {
              density: 'comfortable',
              variant: 'outlined',
            },
            VCarousel: {
              hideDelimiterBackground: true,
              showArrows: 'hover',
            },
          },
        },
      },
    },
    '@natholdallas/i18n': {},
    '@natholdallas/infra': {},
  },

  setup(_options, nuxt) {
    const resolver = createResolver(import.meta.url)

    nuxt.options.postcss.plugins['@tailwindcss/postcss'] = {}

    addComponentsDir({
      path: resolver.resolve('./components/modules'),
      prefix: 'Vx',
    })
    addComponentsDir({
      path: resolver.resolve('./components'),
    })

    addImportsDir([resolver.resolve('./composables'), resolver.resolve('./lib')])
  },
})
