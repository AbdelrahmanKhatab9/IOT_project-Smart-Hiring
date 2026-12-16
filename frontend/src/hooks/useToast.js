import { useApp } from '../contexts/AppContext';

export function useToast() {
  return useApp().toast;
}
