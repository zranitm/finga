import { settings } from '@/state/settings';
import { resetAllStores } from '@/state/store';

export function resetStores(): void {
  resetAllStores();
  settings.getState().setLoaded(true); // a test starts as an account whose settings were read; one about the read starts from false
}
