// A window that takes no game keys while it is open, as a modal dialog doesn't: it registers among the modals, and Esc, while it is the newest, closes it.
import { useEffect, useRef } from 'react';

import { openModal } from './modals';

export function useModalWindow(onClose: () => void): void {
  const close = useRef(onClose);
  useEffect(() => {
    close.current = onClose;
  });
  useEffect(() => {
    const open = openModal();
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && open.newest()) {
        e.preventDefault();
        close.current();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => {
      window.removeEventListener('keydown', onKeyDown);
      open.close();
    };
  }, []);
}
