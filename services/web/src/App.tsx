import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { Navigate, Route, Routes, useLocation, useNavigate } from 'react-router-dom'
import Header from './components/Header'
import QuemSomos from './pages/QuemSomos/QuemSomos'
import PainelDocente from './pages/PainelDocente/PainelDocente'
import Candidatura from './pages/Candidatura/Candidatura'
import GrafoConhecimento from './pages/GrafoConhecimento/GrafoConhecimento'
import Gestao from './pages/Gestao/Gestao'
import GestaoDocentes from './pages/GestaoDocentes/GestaoDocentes'
import Login from './pages/Login/Login'
import CadastrarTema from './pages/CadastrarTema/CadastrarTema'
import EditarTema from './pages/EditarTema/EditarTema'
import VisualizarTema from './pages/VisualizarTema/VisualizarTema'
import {
  ForbiddenPage,
  InternalServerErrorPage,
  NotFoundPage,
} from './pages/Errors/ErrorPages'
import type { NavigationPage, NavigationState, PageId, UserProfile } from './types'
import { PAGE_PATHS, buildEditThemePath, buildViewThemePath } from './routes'
import {
  fetchCurrentUser,
  logoutCurrentUser,
  profileFromRoles,
  type AuthUser,
} from './lib/auth'
import './App.css'

const pageTitles: Record<string, string> = {
  '/': 'Quem somos?',
  '/docente/perfil': 'Perfil',
  '/candidatura': 'Candidatura para orientação',
  '/grafo': 'Grafo de conhecimento',
  '/docente/perfil/tema/cadastrar': 'Cadastrar tema',
  '/docente/perfil/tema/editar': 'Editar tema',
  '/gestao': 'Gestão',
  '/gestao/docentes': 'Gestão de docentes',
  '/login': 'Entre na Bússola',
  '/403': 'Acesso não autorizado',
  '/404': 'Página não encontrada',
  '/500': 'Erro interno',
}

const pages: readonly NavigationPage[] = [
  {
    id: 'sobre',
    label: 'Quem somos?',
    access: ['guest', 'student', 'docente', 'coordenador'],
    showInMenu: false,
  },
  {
    id: 'docentes',
    label: 'Perfil',
    access: ['student', 'docente', 'coordenador'],
  },
  {
    id: 'candidatura',
    label: 'Candidatura',
    access: ['student'],
    showInMenu: false,
  },
  {
    id: 'grafo',
    label: 'Grafo de conhecimento',
    access: ['student', 'docente', 'coordenador'],
    showInMenu: false,
  },
  {
    id: 'encontrar-orientacao',
    label: 'Encontrar orientação',
    access: ['student', 'docente', 'coordenador'],
  },
  {
    id: 'cadastrar-tema',
    label: 'Cadastrar tema',
    access: ['docente'],
    showInMenu: false,
  },
  {
    id: 'editar-tema',
    label: 'Editar tema',
    access: ['docente'],
    showInMenu: false,
  },
  {
    id: 'visualizar-tema',
    label: 'Visualizar tema',
    access: ['student', 'docente', 'coordenador'],
    showInMenu: false,
  },
  {
    id: 'gestao',
    label: 'Gestão',
    access: ['coordenador'],
  },
  {
    id: 'gestao-docentes',
    label: 'Gestão de docentes',
    access: ['coordenador'],
    showInMenu: false,
  },
]

function RouteFocusManager() {
  const { pathname } = useLocation()
  const previousPath = useRef(pathname)

  useEffect(() => {
    const heading = document
      .querySelector('#main-content h1')
      ?.textContent?.trim()
    document.title = `Bússola | ${heading ?? pageTitles[pathname] ?? 'Página não encontrada'}`
    if (previousPath.current !== pathname) {
      previousPath.current = pathname
      window.scrollTo(0, 0)
      document.getElementById('main-content')?.focus({ preventScroll: true })
    }
  }, [pathname])

  return null
}

interface ProtectedPageProps {
  page: PageId
  profile: UserProfile
  children: ReactNode
  onSignIn: () => void
}

function ProtectedPage({ page, profile, children, onSignIn }: ProtectedPageProps) {
  const allowedProfiles = pages.find((item) => item.id === page)?.access ?? []
  const canAccess = allowedProfiles.includes(profile)

  if (!canAccess) {
    return <ForbiddenPage onSignIn={onSignIn} />
  }

  return children
}

function AppRoutes({
  profile,
  user,
  onLogin,
}: {
  profile: UserProfile
  user: AuthUser | null
  onLogin: (user: AuthUser) => void
}) {
  const navigate = useNavigate()
  const goTo = useCallback(
    (page: PageId, state?: NavigationState) => {
      if (page === 'editar-tema') {
        const topicId = state?.topicId?.trim()
        navigate(
          topicId ? buildEditThemePath(topicId) : PAGE_PATHS.docentes,
          state ? { state } : undefined,
        )
        return
      }
      if (page === 'visualizar-tema') {
        const topicId = state?.topicId?.trim()
        navigate(
          topicId ? buildViewThemePath(topicId) : PAGE_PATHS.docentes,
          state ? { state } : undefined,
        )
        return
      }
      navigate(PAGE_PATHS[page], state ? { state } : undefined)
    },
    [navigate],
  )
  const goToLogin = useCallback(() => {
    navigate('/login')
  }, [navigate])

  return (
    <Routes>
      <Route
        path="/"
        element={
          <QuemSomos
            onNavigate={goTo}
            onSignIn={goToLogin}
            isLoggedIn={profile !== 'guest'}
          />
        }
      />
      <Route path="/login" element={<Login onLogin={onLogin} />} />
      <Route
        path="/docente/perfil"
        element={
          <ProtectedPage page="docentes" profile={profile} onSignIn={goToLogin}>
            <PainelDocente profile={profile} onNavigate={goTo} />
          </ProtectedPage>
        }
      />
      <Route path="/docentes" element={<Navigate to="/docente/perfil" replace />} />
      <Route
        path="/candidatura"
        element={
          <ProtectedPage page="candidatura" profile={profile} onSignIn={goToLogin}>
            <Candidatura onNavigate={goTo} user={user} />
          </ProtectedPage>
        }
      />
      <Route
        path="/grafo"
        element={
          <ProtectedPage page="grafo" profile={profile} onSignIn={goToLogin}>
            <GrafoConhecimento />
          </ProtectedPage>
        }
      />
      <Route
        path="/encontrar-orientacao"
        element={<Navigate to="/grafo" replace />}
      />
      <Route
        path="/docente/perfil/tema/cadastrar"
        element={
          <ProtectedPage page="cadastrar-tema" profile={profile} onSignIn={goToLogin}>
            <CadastrarTema onNavigate={goTo} />
          </ProtectedPage>
        }
      />
      <Route
        path="/cadastrar-tema"
        element={<Navigate to="/docente/perfil/tema/cadastrar" replace />}
      />
      <Route
        path="/docente/perfil/tema/:topicId/editar"
        element={
          <ProtectedPage page="editar-tema" profile={profile} onSignIn={goToLogin}>
            <EditarTema onNavigate={goTo} />
          </ProtectedPage>
        }
      />
      <Route
        path="/docente/perfil/tema/:themeId"
        element={
          <ProtectedPage page="visualizar-tema" profile={profile} onSignIn={goToLogin}>
            <VisualizarTema onNavigate={goTo} />
          </ProtectedPage>
        }
      />
      <Route
        path="/gestao"
        element={
          <ProtectedPage page="gestao" profile={profile} onSignIn={goToLogin}>
            <Gestao onNavigate={goTo} />
          </ProtectedPage>
        }
      />
      <Route
        path="/gestao/docentes"
        element={
          <ProtectedPage page="gestao-docentes" profile={profile} onSignIn={goToLogin}>
            <GestaoDocentes onNavigate={goTo} />
          </ProtectedPage>
        }
      />
      <Route path="/403" element={<ForbiddenPage onSignIn={goToLogin} />} />
      <Route path="/404" element={<NotFoundPage />} />
      <Route path="/500" element={<InternalServerErrorPage />} />
      <Route path="*" element={<NotFoundPage />} />
    </Routes>
  )
}

function App() {
  const navigate = useNavigate()
  const location = useLocation()
  const [authUser, setAuthUser] = useState<AuthUser | null>(null)
  const [authLoading, setAuthLoading] = useState(true)

  useEffect(() => {
    const controller = new AbortController()
    let active = true

    fetchCurrentUser(controller.signal)
      .then((user) => {
        if (active) setAuthUser(user)
      })
      .catch(() => {
        if (active) setAuthUser(null)
      })
      .finally(() => {
        if (active) setAuthLoading(false)
      })

    return () => {
      active = false
      controller.abort()
    }
  }, [])

  const profile: UserProfile = authUser
    ? profileFromRoles(authUser.roles ?? [])
    : 'guest'

  const visiblePages = pages
    .filter(
      (page) =>
        page.access.includes(profile) &&
        page.showInMenu !== false &&
        !(profile === 'student' && page.id === 'docentes'),
    )
    .map((page) =>
      profile !== 'student' && page.id === 'encontrar-orientacao'
        ? { ...page, label: 'Pesquisar' }
        : page,
    )

  const handleLogin = useCallback((user: AuthUser) => {
    setAuthUser(user)
  }, [])

  const handleSignOut = useCallback(async () => {
    try {
      await logoutCurrentUser()
    } finally {
      setAuthUser(null)
      navigate('/')
    }
  }, [navigate])

  const handleSignIn = useCallback(() => {
    navigate('/login')
  }, [navigate])

  return (
    <div className="app-shell">
      <a className="skip-link" href="#main-content">
        Ir para o conteúdo principal
      </a>
      <RouteFocusManager />
      <Header
        pages={visiblePages}
        user={authUser}
        authLoading={authLoading}
        profile={profile}
        onSignIn={handleSignIn}
        onSignOut={handleSignOut}
        pathname={location.pathname}
      />

      <div className="page-content-wrapper">
        <AppRoutes profile={profile} user={authUser} onLogin={handleLogin} />
      </div>
    </div>
  )
}

export default App
