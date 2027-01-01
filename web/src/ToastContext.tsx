import { createContext, useContext, useState, useCallback, useMemo, useRef, useEffect, ReactNode } from 'react';
import { Check, X, AlertTriangle, Info } from 'lucide-react';
import { createPortal } from 'react-dom';

export interface Toast {
  id: number;
  type: 'success' | 'error' | 'warning' | 'info';
  title?: string;
  message: string;
  duration?: number;
  action?: { label: string; onClick: () => void };
}

interface ToastContextValue {
  toasts: Toast[];
  addToast: (toast: Omit<Toast, 'id'>) => void;
  removeToast: (id: number) => void;
  pauseToast: (id: number) => void;
  resumeToast: (id: number) => void;
  clearToasts: () => void;
}

const ToastContext = createContext<ToastContextValue | null>(null);

let toastIdCounter = 0;

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([]);
  const timersRef = useRef<Map<number, { timerId: number | null; startedAt: number; remaining: number }>>(new Map());

  useEffect(() => () => {
    timersRef.current.forEach(({ timerId }) => { if (timerId !== null) window.clearTimeout(timerId); });
    timersRef.current.clear();
  }, []);

  const scheduleRemoval = useCallback((id: number, delay: number) => {
    const existing = timersRef.current.get(id);
    if (existing && existing.timerId !== null) window.clearTimeout(existing.timerId);
    const timerId = window.setTimeout(() => {
      timersRef.current.delete(id);
      setToasts((prev) => prev.filter((t) => t.id !== id));
    }, delay);
    timersRef.current.set(id, { timerId, startedAt: Date.now(), remaining: delay });
  }, []);

  const addToast = useCallback((toast: Omit<Toast, 'id'>) => {
    const id = ++toastIdCounter;
    const newToast = { ...toast, id };
    setToasts((prev) => [...prev, newToast]);

    const duration = toast.duration ?? 5000;
    if (duration > 0) scheduleRemoval(id, duration);
  }, [scheduleRemoval]);

  const removeToast = useCallback((id: number) => {
    const entry = timersRef.current.get(id);
    if (entry) {
      if (entry.timerId !== null) window.clearTimeout(entry.timerId);
      timersRef.current.delete(id);
    }
    setToasts((prev) => prev.filter((t) => t.id !== id));
  }, []);

  const pauseToast = useCallback((id: number) => {
    const entry = timersRef.current.get(id);
    if (!entry || entry.timerId === null) return;
    window.clearTimeout(entry.timerId);
    entry.timerId = null;
    entry.remaining = Math.max(0, entry.remaining - (Date.now() - entry.startedAt));
  }, []);

  const resumeToast = useCallback((id: number) => {
    const entry = timersRef.current.get(id);
    if (!entry || entry.timerId !== null) return;
    scheduleRemoval(id, Math.max(1000, entry.remaining));
  }, [scheduleRemoval]);

  const clearToasts = useCallback(() => {
    timersRef.current.forEach(({ timerId }) => { if (timerId !== null) window.clearTimeout(timerId); });
    timersRef.current.clear();
    setToasts([]);
  }, []);

  const value = useMemo(
    () => ({ toasts, addToast, removeToast, pauseToast, resumeToast, clearToasts }),
    [toasts, addToast, removeToast, pauseToast, resumeToast, clearToasts]
  );

  return <ToastContext.Provider value={value}>{children}</ToastContext.Provider>;
}

export function useToast() {
  const context = useContext(ToastContext);
  if (!context) {
    throw new Error('useToast must be used within a ToastProvider');
  }
  return context;
}

// Convenience hooks for common toast types
export function useToastActions() {
  const { addToast } = useToast();

  const success = useCallback((message: string, title?: string, options?: { duration?: number; action?: Toast['action'] }) => {
    addToast({ type: 'success', message, title, ...options });
  }, [addToast]);

  const error = useCallback((message: string, title?: string, options?: { duration?: number; action?: Toast['action'] }) => {
    addToast({ type: 'error', message, title, ...options });
  }, [addToast]);

  const warning = useCallback((message: string, title?: string, options?: { duration?: number; action?: Toast['action'] }) => {
    addToast({ type: 'warning', message, title, ...options });
  }, [addToast]);

  const info = useCallback((message: string, title?: string, options?: { duration?: number; action?: Toast['action'] }) => {
    addToast({ type: 'info', message, title, ...options });
  }, [addToast]);

  return useMemo(() => ({ success, error, warning, info }), [success, error, warning, info]);
}

// ============================================
// GLOBAL TOAST CONTAINER (renders via portal)
// ============================================

export function ToastContainer() {
  const { toasts, removeToast, pauseToast, resumeToast } = useToast();
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const el = containerRef.current as (HTMLDivElement & { showPopover?: () => void; hidePopover?: () => void }) | null;
    if (!el || typeof el.showPopover !== 'function') return;
    const promote = () => {
      try {
        if (toasts.length > 0) {
          if (el.matches(':popover-open')) el.hidePopover?.();
          el.showPopover?.();
        } else if (el.matches(':popover-open')) {
          el.hidePopover?.();
        }
      } catch { /* Fallback to fixed z-index positioning if popover unsupported. */ }
    };
    promote();
    if (toasts.length === 0) return;
    // Re-promote popover above any native <dialog>.showModal() opened after the toast.
    const observer = new MutationObserver((mutations) => {
      for (const m of mutations) {
        if (m.type === 'attributes' && m.attributeName === 'open' && m.target instanceof HTMLDialogElement && m.target.open) {
          promote();
          return;
        }
      }
    });
    observer.observe(document.body, { subtree: true, attributes: true, attributeFilter: ['open'] });
    return () => observer.disconnect();
  }, [toasts.length]);

  return createPortal(
    <div ref={containerRef} popover="manual" className="toast-container" aria-label="Notifications">
      {toasts.map((toast) => (
        <div
          key={toast.id}
          role={toast.type === 'error' ? 'alert' : 'status'}
          aria-live={toast.type === 'error' ? 'assertive' : 'polite'}
          onMouseEnter={() => pauseToast(toast.id)}
          onMouseLeave={() => resumeToast(toast.id)}
          onFocus={() => pauseToast(toast.id)}
          onBlur={() => resumeToast(toast.id)}
          className={`toast toast-${toast.type} flex items-start gap-3 px-4 py-3 rounded-xl shadow-xl border animate-slide-in-right`}
        >
          <div className="toast-icon flex-shrink-0 mt-0.5" aria-hidden="true">
            {toast.type === 'success' && <Check className="w-5 h-5" style={{ color: 'var(--color-success)' }} />}
            {toast.type === 'error' && <X className="w-5 h-5" style={{ color: 'var(--color-error)' }} />}
            {toast.type === 'warning' && <AlertTriangle className="w-5 h-5" style={{ color: 'var(--color-warning)' }} />}
            {toast.type === 'info' && <Info className="w-5 h-5" style={{ color: 'var(--color-purple)' }} />}
          </div>
          <div className="toast-content flex-1 min-w-0">
            {toast.title && <p className="toast-title">{toast.title}</p>}
            <p className="toast-message">{toast.message}</p>
          </div>
          <div className="flex items-center gap-2">
            {toast.action && (
              <button type="button" onClick={toast.action.onClick} className="text-sm font-medium underline hover:no-underline">
                {toast.action.label}
              </button>
            )}
            <button type="button" aria-label="Dismiss notification" onClick={() => removeToast(toast.id)} className="toast-close">
              <X className="w-4 h-4" aria-hidden="true" />
            </button>
          </div>
        </div>
      ))}
    </div>,
    document.body
  );
}