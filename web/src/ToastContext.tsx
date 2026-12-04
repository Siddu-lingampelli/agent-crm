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
  clearToasts: () => void;
}

const ToastContext = createContext<ToastContextValue | null>(null);

let toastIdCounter = 0;

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([]);
  const timersRef = useRef<Map<number, number>>(new Map());

  useEffect(() => () => {
    timersRef.current.forEach((timerId) => window.clearTimeout(timerId));
    timersRef.current.clear();
  }, []);

  const addToast = useCallback((toast: Omit<Toast, 'id'>) => {
    const id = ++toastIdCounter;
    const newToast = { ...toast, id };
    setToasts((prev) => [...prev, newToast]);

    // Auto-remove after duration
    const duration = toast.duration ?? 5000;
    if (duration > 0) {
      const timerId = window.setTimeout(() => {
        timersRef.current.delete(id);
        setToasts((prev) => prev.filter((t) => t.id !== id));
      }, duration);
      timersRef.current.set(id, timerId);
    }
  }, []);

  const removeToast = useCallback((id: number) => {
    const timerId = timersRef.current.get(id);
    if (timerId !== undefined) {
      window.clearTimeout(timerId);
      timersRef.current.delete(id);
    }
    setToasts((prev) => prev.filter((t) => t.id !== id));
  }, []);

  const clearToasts = useCallback(() => {
    timersRef.current.forEach((timerId) => window.clearTimeout(timerId));
    timersRef.current.clear();
    setToasts([]);
  }, []);

  const value = useMemo(
    () => ({ toasts, addToast, removeToast, clearToasts }),
    [toasts, addToast, removeToast, clearToasts]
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

  return { success, error, warning, info };
}

// ============================================
// GLOBAL TOAST CONTAINER (renders via portal)
// ============================================

export function ToastContainer() {
  const { toasts, removeToast } = useToast();

  return createPortal(
    <div className="toast-container" aria-live="polite" aria-label="Notifications">
      {toasts.map((toast) => (
        <div
          key={toast.id}
          className={`toast toast-${toast.type} flex items-start gap-3 px-4 py-3 rounded-xl shadow-xl border animate-slide-in-right`}
        >
          <div className="toast-icon flex-shrink-0 mt-0.5">
            {toast.type === 'success' && <Check className="w-5 h-5 text-orange-600" />}
            {toast.type === 'error' && <X className="w-5 h-5 text-red-600" />}
            {toast.type === 'warning' && <AlertTriangle className="w-5 h-5 text-orange-600" />}
            {toast.type === 'info' && <Info className="w-5 h-5 text-neutral-700" />}
          </div>
          <div className="toast-content flex-1 min-w-0">
            {toast.title && <p className="toast-title">{toast.title}</p>}
            <p className="toast-message">{toast.message}</p>
          </div>
          <div className="flex items-center gap-2">
            {toast.action && (
              <button onClick={toast.action.onClick} className="text-sm font-medium underline hover:no-underline">
                {toast.action.label}
              </button>
            )}
            <button type="button" aria-label="Dismiss notification" onClick={() => removeToast(toast.id)} className="toast-close">
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>
      ))}
    </div>,
    document.body
  );
}