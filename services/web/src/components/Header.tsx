import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { ChevronDown, LogOut } from 'lucide-react'
import type { NavigationPage, UserProfile } from '../types'
import {
  displayNameForUser,
  initialForUser,
  roleLabelForProfile,
  type AuthUser,
} from '../lib/auth'
import Menu from './Menu'
import './Header.css'

interface HeaderProps {
  pages: readonly NavigationPage[]
  user: AuthUser | null
  authLoading: boolean
  profile: UserProfile
  onSignIn: () => void
  onSignOut: () => void
  pathname: string
}

function Header({ pages, user, authLoading, profile, onSignIn, onSignOut, pathname }: HeaderProps) {
  const displayName = user ? displayNameForUser(user) : ''
  const roleLabel = roleLabelForProfile(profile)
  const [menuOpen, setMenuOpen] = useState(false)
  const menuRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!menuOpen) return undefined

    const handlePointerDown = (event: PointerEvent) => {
      if (menuRef.current && !menuRef.current.contains(event.target as Node)) {
        setMenuOpen(false)
      }
    }
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setMenuOpen(false)
    }

    document.addEventListener('pointerdown', handlePointerDown)
    document.addEventListener('keydown', handleKeyDown)
    return () => {
      document.removeEventListener('pointerdown', handlePointerDown)
      document.removeEventListener('keydown', handleKeyDown)
    }
  }, [menuOpen])

  return (
    <header className="app-header">
      <Link className="app-brand" to="/" aria-label="Bússola — início">
        <img className="app-brand__image" src="/bussola.png" alt="" />
        <span className="app-brand__text">Bússola</span>
      </Link>

      <Menu pages={pages} pathname={pathname} />

      <div className="header-account">
        {authLoading ? (
          <button
            type="button"
            className="google-login-button"
            disabled
            aria-busy="true"
          >
            Entrar
          </button>
        ) : user ? (
          <div className="header-profile-menu" ref={menuRef}>
            <button
              type="button"
              className="header-profile"
              aria-haspopup="menu"
              aria-expanded={menuOpen}
              aria-label={`Perfil de ${displayName}`}
              title={user.email}
              onClick={() => setMenuOpen((open) => !open)}
            >
              {user.picture_url ? (
                <img
                  className="header-profile__avatar"
                  src={user.picture_url}
                  alt=""
                  referrerPolicy="no-referrer"
                />
              ) : (
                <span className="header-profile__avatar" aria-hidden="true">
                  {initialForUser(user)}
                </span>
              )}
              <span className="header-profile__info">
                <span className="header-profile__name">{displayName}</span>
                <span className="header-profile__role">{roleLabel}</span>
              </span>
              <ChevronDown
                className="header-profile__chevron"
                aria-hidden="true"
                focusable="false"
              />
            </button>
            {menuOpen && (
              <div className="header-profile__dropdown" role="menu" aria-label="Menu do perfil">
                <p className="header-profile__dropdown-email" title={user.email}>
                  {user.email}
                </p>
                <button
                  type="button"
                  className="header-profile__signout"
                  role="menuitem"
                  onClick={() => {
                    setMenuOpen(false)
                    onSignOut()
                  }}
                >
                  <LogOut aria-hidden="true" focusable="false" />
                  <span>Sair</span>
                </button>
              </div>
            )}
          </div>
        ) : (
          <button
            type="button"
            className="google-login-button"
            onClick={onSignIn}
          >
            Entrar
          </button>
        )}
      </div>
    </header>
  )
}

export default Header
