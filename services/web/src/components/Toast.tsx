import { useEffect } from 'react'
import { AlertCircle, CheckCircle2, X } from 'lucide-react'
import './Toast.css'

interface ToastProps {
  message: string
  variant?: 'success' | 'error'
  durationMs?: number
  onDismiss: () => void
}

export function Toast({
  message,
  variant = 'success',
  durationMs = 5000,
  onDismiss,
}: ToastProps) {
  useEffect(() => {
    const timeoutId = window.setTimeout(onDismiss, durationMs)
    return () => window.clearTimeout(timeoutId)
  }, [durationMs, onDismiss])

  const Icon = variant === 'error' ? AlertCircle : CheckCircle2

  return (
    <div
      className={`app-toast app-toast--${variant}`}
      role={variant === 'error' ? 'alert' : 'status'}
      aria-live={variant === 'error' ? 'assertive' : 'polite'}
      aria-atomic="true"
    >
      <Icon className="app-toast__icon" aria-hidden="true" focusable="false" />
      <p className="app-toast__message">{message}</p>
      <button
        className="app-toast__close"
        type="button"
        onClick={onDismiss}
        aria-label="Fechar notificação"
      >
        <X aria-hidden="true" focusable="false" />
      </button>
    </div>
  )
}
