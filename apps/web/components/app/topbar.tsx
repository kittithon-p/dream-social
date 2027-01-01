'use client'

import { useMutation } from '@tanstack/react-query'
import { Code, Languages, LogOut, Menu, Monitor, Moon, Scale, Settings, ShieldCheck, Sun, UserRound } from 'lucide-react'
import Link from 'next/link'
import { useTheme } from 'next-themes'
import { toast } from 'sonner'

import { LanguageList } from '@/components/common/language-picker'
import { WaitingText } from '@/components/common/waiting'
import { useBranding } from '@/components/providers/branding-provider'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { api } from '@/lib/api/endpoints'
import { useSetUser } from '@/lib/api/hooks'
import { beforeLeaving } from '@/lib/unsaved'
import { errorMessage } from '@/lib/errors'
import type { AppLocale } from '@/lib/i18n'
import { loadDictionary } from '@/lib/i18n/load'
import { useUiStore } from '@/lib/stores/ui-store'

import { useApp } from './app-context'
import { BrandFilter } from './brand-filter'
import { NotificationBell } from './notification-bell'
import { useSignOut } from './use-sign-out'
import { avatarInitial } from '@/lib/initials'

export function Topbar() {
  const { dict } = useI18n()
  const setMobileOpen = useUiStore((state) => state.setMobileNavOpen)
  return (
    <header className="sticky top-0 z-30 flex h-16 items-center gap-3 border-b border-border bg-background/95 px-4 backdrop-blur supports-[backdrop-filter]:bg-background/80 sm:px-6 lg:px-8">
      <Button type="button" variant="ghost" size="icon" className="lg:hidden" onClick={() => setMobileOpen(true)} aria-label={dict.common.openMenu}>
        <Menu aria-hidden />
      </Button>
      <BrandFilter />
      <div className="ms-auto flex items-center gap-1">
        <NotificationBell />
        <ThemeMenu />
        <AccountMenu />
      </div>
    </header>
  )
}

function ThemeMenu() {
  const { dict } = useI18n()
  const { theme, setTheme } = useTheme()
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button type="button" variant="ghost" size="icon" aria-label={dict.shell.theme}>
          <Sun className="dark:hidden" aria-hidden />
          <Moon className="hidden dark:block" aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-44">
        <DropdownMenuLabel className="text-xs text-muted-foreground">{dict.shell.theme}</DropdownMenuLabel>
        <DropdownMenuRadioGroup value={theme ?? 'system'} onValueChange={setTheme}>
          <DropdownMenuRadioItem value="light" className="gap-2">
            <Sun className="size-4" aria-hidden />
            {dict.shell.themeLight}
          </DropdownMenuRadioItem>
          <DropdownMenuRadioItem value="dark" className="gap-2">
            <Moon className="size-4" aria-hidden />
            {dict.shell.themeDark}
          </DropdownMenuRadioItem>
          <DropdownMenuRadioItem value="system" className="gap-2">
            <Monitor className="size-4" aria-hidden />
            {dict.shell.themeSystem}
          </DropdownMenuRadioItem>
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function AccountMenu() {
  const { dict, locale } = useI18n()
  const branding = useBranding()
  const { user } = useApp()
  const setUser = useSetUser()
  const signOut = useSignOut()
  const localeMutation = useMutation({
    mutationFn: (next: AppLocale) => api.me.update({ locale: next }),
    onSuccess: async ({ user: updated }) => {
      await setUser({ locale: updated.locale })
      void loadDictionary(updated.locale).then((next) => toast.success(next.shell.languageChanged))
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  const initial = avatarInitial(user.display_name || user.email)

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button type="button" variant="ghost" className="h-10 gap-2 px-1.5 sm:px-2" aria-label={`${dict.shell.account}: ${user.display_name || user.email}`}>
          <span className="flex size-8 items-center justify-center rounded-full bg-primary text-sm font-semibold text-primary-foreground before:content-[attr(data-initials)]" data-initials={initial} aria-hidden />
          <span dir="auto" className="hidden max-w-40 truncate text-sm font-medium md:block">{user.display_name || user.email}</span>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-64">
        <DropdownMenuLabel className="font-normal">
          <span dir="auto" className="block truncate font-medium">{user.display_name}</span>
          <span dir="auto" className="block truncate text-xs text-muted-foreground">{user.email}</span>
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        <DropdownMenuItem asChild>
          <Link href="/settings?tab=profile" className="gap-2">
            <UserRound className="size-4" aria-hidden />
            {dict.shell.profile}
          </Link>
        </DropdownMenuItem>
        <DropdownMenuItem asChild>
          <Link href="/settings?tab=security" className="gap-2">
            <ShieldCheck className="size-4" aria-hidden />
            {dict.shell.security}
          </Link>
        </DropdownMenuItem>
        <DropdownMenuItem asChild>
          <Link href="/settings?tab=workspace" className="gap-2">
            <Settings className="size-4" aria-hidden />
            {dict.nav.items.settings}
          </Link>
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuLabel className="flex items-center gap-2 text-xs font-normal text-muted-foreground">
          <Languages className="size-3.5" aria-hidden />
          {dict.shell.language}
        </DropdownMenuLabel>
        <div className="px-1 pb-1" onKeyDown={(event) => event.stopPropagation()}>
          <LanguageList value={locale} onSelect={(next) => (next === locale ? undefined : localeMutation.mutate(next))} />
        </div>
        <DropdownMenuSeparator />
        {/* The licence and the source stay reachable whatever the brand. */}
        <DropdownMenuItem asChild>
          <a href={branding.license_url} target="_blank" rel="noreferrer noopener" className="gap-2">
            <Scale className="size-4" aria-hidden />
            {branding.license_name}
          </a>
        </DropdownMenuItem>
        <DropdownMenuItem asChild>
          <a href={branding.source_url} target="_blank" rel="noreferrer noopener" className="gap-2">
            <Code className="size-4" aria-hidden />
            {dict.auth.sourceCode}
          </a>
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          onSelect={(event) => {
            event.preventDefault()
            beforeLeaving(() => signOut.mutate(), { inPlace: true })
          }}
          disabled={signOut.isPending}
          className="gap-2"
        >
          <LogOut className="size-4" aria-hidden />
          <WaitingText pending={signOut.isPending} label={dict.shell.signingOut}>{dict.shell.signOut}</WaitingText>
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
