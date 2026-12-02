import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { Eye, EyeOff } from 'lucide-react'
import { ApiError, buildApiUrl, fetchJson } from '../../lib/api'
import type { AuthUser } from '../../lib/auth'
import './Login.css'

function Login({ onLogin }: { onLogin: (user: AuthUser) => void }) {
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')

  // Erro trazido pelo callback do Google (`PostErrorURL` + `?error=`):
  // sem isso, uma falha (ex.: e-mail fora de `@utfpr.edu.br`) volta ao
  // formulário sem nenhuma mensagem e parece que "nada aconteceu".
  const googleError = searchParams.get('error')
  const googleErrorMessage =
    googleError === 'dominio'
      ? 'Sua conta Google não tem um e-mail @utfpr.edu.br verificado. Use uma conta institucional.'
      : googleError
        ? 'Não foi possível concluir o login com o Google. Tente novamente.'
        : ''
  const shownError = error || googleErrorMessage

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setSubmitting(true)
    setError('')

    try {
      const response = await fetchJson<AuthUser>('/auth/v1/password/login', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email: email.trim(), password }),
      })
      onLogin({
        ...response,
        roles: Array.isArray(response.roles) ? response.roles : [],
      })
      navigate('/', { replace: true })
    } catch (loginError: unknown) {
      setError(
        loginError instanceof ApiError
          ? loginError.status === 404
            ? 'O login com e-mail e senha não está habilitado neste ambiente. Use o acesso Google.'
            : loginError.status === 401
              ? 'E-mail ou senha inválidos.'
              : loginError.message
          : 'Não foi possível entrar. Tente novamente.',
      )
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <main className="login-page" id="main-content" tabIndex={-1}>
      <section className="login-page__hero" aria-labelledby="login-welcome-title">
        <img className="login-page__compass" src="/bussola.png" alt="" aria-hidden="true" />
        <h1 id="login-welcome-title">Encontre seu caminho para uma boa orientação.</h1>
        <p>
          Conecte-se à Bússola para acompanhar sua jornada de orientação e dar o próximo passo no seu TCC.
        </p>
        <p className="login-page__tagline">Sua trajetória, com mais direção.</p>
        <small>Bússola · Orientação para o seu TCC</small>
      </section>

      <section className="login-card" aria-labelledby="login-title">
        <h2 id="login-title">Entre na Bússola</h2>
        <p>Use sua conta Google ou seu e-mail e senha.</p>
        <a className="login-card__google" href={buildApiUrl('/auth/v1/google/login')}>
          Continuar com Google
        </a>
        <div className="login-card__divider" aria-hidden="true">
          <span />
          <span>ou entre com e-mail</span>
          <span />
        </div>

        <form className="login-form" onSubmit={handleSubmit} aria-busy={submitting}>
          <div className="login-form__field">
            <label htmlFor="login-email">E-mail</label>
            <input
              autoComplete="email"
              id="login-email"
              name="email"
              type="email"
              required
              value={email}
              onChange={(event) => setEmail(event.target.value)}
              placeholder="seuemail@exemplo.com"
            />
          </div>
          <div className="login-form__field">
            <div className="login-form__password-label">
              <label htmlFor="login-password">Senha</label>
              <button type="button" className="login-form__forgot" disabled>
                Esqueci minha senha
              </button>
            </div>
            <div className="login-form__password-input">
              <input
                autoComplete="current-password"
                id="login-password"
                name="password"
                type={showPassword ? 'text' : 'password'}
                required
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                placeholder="Digite sua senha"
              />
              <button
                type="button"
                className="login-form__show-password"
                aria-label={showPassword ? 'Ocultar senha' : 'Mostrar senha'}
                aria-pressed={showPassword}
                onClick={() => setShowPassword((visible) => !visible)}
              >
                {showPassword
                  ? <EyeOff aria-hidden="true" focusable="false" />
                  : <Eye aria-hidden="true" focusable="false" />}
                <span>{showPassword ? 'Ocultar' : 'Mostrar'}</span>
              </button>
            </div>
          </div>
          {shownError && <p className="login-form__error" role="alert">{shownError}</p>}
          <button className="login-form__submit" type="submit" disabled={submitting}>
            {submitting ? 'Entrando...' : 'Entrar'}
          </button>
        </form>
        <Link className="login-card__back" to="/">Voltar à página inicial</Link>
      </section>
    </main>
  )
}

export default Login
